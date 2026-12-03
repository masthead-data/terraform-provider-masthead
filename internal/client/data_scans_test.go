package masthead

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const scanJSON = `{"id":42,"name":"Orders nulls","description":"d","project":"p","table":"p.dq.orders",` +
	`"type":"ANALYSIS","frequency":86400,"processDelayHours":6,"isActive":true,"source":"API",` +
	`"createdByType":"API_TOKEN","createdAt":"2026-11-23T10:00:00Z"}`

func newScanTestClient(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(h)
	t.Cleanup(server.Close)
	token := "test-token"
	c, err := NewClient(&token, 0)
	if err != nil {
		t.Fatal(err)
	}
	c.HostURL = server.URL
	return c
}

// A create is a dry run, then the real call, both with the frequency sent by name.
func TestCreateDataScanDryRunThenCreate(t *testing.T) {
	var calls []string
	c := newScanTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var got DataScanCreateRequest
		if err := json.Unmarshal(body, &got); err != nil || got.Frequency == nil || *got.Frequency != "DAILY" {
			t.Errorf("body %s: want frequency DAILY", body)
		}
		if r.Header.Get("X-API-TOKEN") != "test-token" {
			t.Error("missing X-API-TOKEN")
		}
		calls = append(calls, r.Method+" "+r.URL.Path+"?"+r.URL.RawQuery)
		if r.URL.Query().Get("dryRun") == "true" {
			_, _ = w.Write([]byte(`{"summary":{"table":"p.dq.orders","series":12,"warnings":["few rows"]},"scan":null}`))
			return
		}
		_, _ = w.Write([]byte(`{"summary":{"table":"p.dq.orders"},"scan":` + scanJSON + `}`))
	})

	daily := "DAILY"
	req := DataScanCreateRequest{Table: "p.dq.orders", Name: "Orders nulls", Frequency: &daily}
	summary, err := c.ValidateDataScan(req)
	if err != nil || summary.Series != 12 || len(summary.Warnings) != 1 {
		t.Fatalf("validate: %+v, %v", summary, err)
	}
	scan, _, err := c.CreateDataScan(req)
	if err != nil || scan.ID != 42 || DataScanFrequencyName(scan.Frequency) != "DAILY" {
		t.Fatalf("create: %+v, %v", scan, err)
	}
	want := []string{"POST /clientApi/data-scans?dryRun=true", "POST /clientApi/data-scans?dryRun=false"}
	if strings.Join(calls, ",") != strings.Join(want, ",") {
		t.Fatalf("calls %v, want %v", calls, want)
	}
}

// A 404 is reported as not found, so the resource can drop it from state.
func TestGetDataScanNotFound(t *testing.T) {
	c := newScanTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"Scan 7 not found"}`))
	})
	if _, err := c.GetDataScan(7); !IsNotFound(err) {
		t.Fatalf("want not found, got %v", err)
	}
}

// metadata-api answers 200 with success=false when data-scan-agent is down; that must be an error.
func TestDataScanServiceUnavailable(t *testing.T) {
	c := newScanTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"success":false,"error":"Data scan service unavailable"}`))
	})
	if _, err := c.GetDataScan(7); err == nil || IsNotFound(err) || !strings.Contains(err.Error(), "unavailable") {
		t.Fatalf("want unavailable error, got %v", err)
	}
	if err := c.DeleteDataScan(7); err == nil {
		t.Fatal("delete: want unavailable error")
	}
}

// Update sends only the fields that are set.
func TestUpdateDataScanSendsSetFields(t *testing.T) {
	c := newScanTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.Method != "PATCH" || string(body) != `{"active":false}` {
			t.Errorf("got %s %s", r.Method, body)
		}
		_, _ = w.Write([]byte(`{"scan":` + scanJSON + `,"summary":null}`))
	})
	inactive := false
	if _, err := c.UpdateDataScan(42, DataScanUpdateRequest{Active: &inactive}); err != nil {
		t.Fatal(err)
	}
}

// A create sends the type, severity and labels; the response carries them back.
func TestCreateDataScanSendsTypeSeverityLabels(t *testing.T) {
	c := newScanTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		want := `{"table":"p.dq.orders","name":"Orders nulls","frequency":"DAILY","type":"ANALYSIS_WITH_THRESHOLD",` +
			`"severity":"P2","labels":{"owner":"data-ops"}}`
		if string(body) != want {
			t.Errorf("body %s, want %s", body, want)
		}
		_, _ = w.Write([]byte(`{"summary":{"table":"p.dq.orders"},"scan":` +
			strings.Replace(scanJSON, `"source":"API"`, `"source":"API","severity":"P2","labels":{"owner":"data-ops"}`, 1) + `}`))
	})
	threshold, severity, daily := "ANALYSIS_WITH_THRESHOLD", "P2", "DAILY"
	scan, _, err := c.CreateDataScan(DataScanCreateRequest{Table: "p.dq.orders", Name: "Orders nulls", Frequency: &daily,
		Type: &threshold, Severity: &severity, Labels: map[string]string{"owner": "data-ops"}})
	if err != nil || scan.Severity == nil || *scan.Severity != "P2" || scan.Labels["owner"] != "data-ops" {
		t.Fatalf("create: %+v, %v", scan, err)
	}
}

// A severity is left out of an update when unset, sent as null to remove it, and sent by name to change it.
func TestUpdateDataScanSeverity(t *testing.T) {
	for _, tc := range []struct {
		name   string
		update DataScanUpdateRequest
		want   string
	}{
		{"unchanged", DataScanUpdateRequest{}, `{}`},
		{"removed", DataScanUpdateRequest{Severity: DataScanSeverityUpdate(nil)}, `{"severity":null}`},
		{"changed", DataScanUpdateRequest{Severity: DataScanSeverityUpdate(func() *string { s := "P4"; return &s }())}, `{"severity":"P4"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newScanTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				if string(body) != tc.want {
					t.Errorf("body %s, want %s", body, tc.want)
				}
				_, _ = w.Write([]byte(`{"scan":` + scanJSON + `,"summary":null}`))
			})
			if _, err := c.UpdateDataScan(42, tc.update); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// Labels are left out of an update when unset, sent as {} to remove them all, and sent in full to change them.
func TestUpdateDataScanLabels(t *testing.T) {
	for _, tc := range []struct {
		name   string
		update DataScanUpdateRequest
		want   string
	}{
		{"unchanged", DataScanUpdateRequest{}, `{}`},
		{"removed", DataScanUpdateRequest{Labels: &map[string]string{}}, `{"labels":{}}`},
		{"changed", DataScanUpdateRequest{Labels: &map[string]string{"owner": "data-ops"}}, `{"labels":{"owner":"data-ops"}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newScanTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				if string(body) != tc.want {
					t.Errorf("body %s, want %s", body, tc.want)
				}
				_, _ = w.Write([]byte(`{"scan":` + scanJSON + `,"summary":null}`))
			})
			if _, err := c.UpdateDataScan(42, tc.update); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// A create with a schedule sends it with its zone and no frequency; the response carries the schedule back.
func TestCreateDataScanSendsSchedule(t *testing.T) {
	c := newScanTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		want := `{"table":"p.dq.orders","name":"Orders nulls","schedule":"0 0 * * SUN-FRI","scheduleTimezone":"Europe/Kyiv"}`
		if string(body) != want {
			t.Errorf("body %s, want %s", body, want)
		}
		_, _ = w.Write([]byte(`{"summary":{"table":"p.dq.orders"},"scan":` + strings.Replace(scanJSON, `"frequency":86400`,
			`"frequency":86400,"schedule":"0 0 * * SUN-FRI","scheduleTimezone":"Europe/Kyiv"`, 1) + `}`))
	})
	schedule, zone := "0 0 * * SUN-FRI", "Europe/Kyiv"
	scan, _, err := c.CreateDataScan(DataScanCreateRequest{Table: "p.dq.orders", Name: "Orders nulls", Schedule: &schedule,
		ScheduleTimezone: &zone})
	if err != nil || scan.Schedule != schedule || scan.ScheduleTimezone != zone || DataScanScheduleFrequency(scan.Schedule, scan.ScheduleTimezone) != "" {
		t.Fatalf("create: %+v, %v", scan, err)
	}
	if DataScanScheduleFrequency("0 0 * * *", "UTC") != "DAILY" || DataScanScheduleFrequency("0 0 * * *", "Europe/Kyiv") != "" {
		t.Fatal("shorthand mapping")
	}
}

// Only the API's 400 for a scan table without rows counts as empty; another status or another 400 does not.
func TestIsDataScanTableEmpty(t *testing.T) {
	empty := `{"success":false,"error":"` + "`p.dq.orders`" + ` returned no rows with timestamp >= 2026-11-19. ` +
		`Masthead backfills from 2026-11-19, so the table needs data in that window.","path":"/clientApi/data-scans"}`
	for _, tc := range []struct {
		name   string
		status int
		body   string
		want   bool
	}{
		{"empty table", http.StatusBadRequest, empty, true},
		{"other 400", http.StatusBadRequest, `{"success":false,"error":"2 row(s) have NULL in table_reference"}`, false},
		{"same text, not a 400", http.StatusInternalServerError, empty, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := &HTTPError{StatusCode: tc.status, err: formatAPIError(tc.status, []byte(tc.body))}
			if got := IsDataScanTableEmpty(err); got != tc.want {
				t.Fatalf("IsDataScanTableEmpty(%v) = %v, want %v", err, got, tc.want)
			}
		})
	}
	if IsDataScanTableEmpty(nil) {
		t.Fatal("nil error counts as empty")
	}
}
