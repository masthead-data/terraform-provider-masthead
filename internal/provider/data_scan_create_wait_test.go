package provider

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	masthead "github.com/masthead-data/terraform-provider-masthead/internal/client"
)

// emptyTableError is the 400 metadata-api passes on from data-scan-agent while the scan table has no rows yet.
const emptyTableError = "{\"success\":false,\"error\":\"`p.dq.orders` returned no rows with timestamp >= 2026-11-19. " +
	"Masthead backfills from 2026-11-19, so the table needs data in that window.\",\"path\":\"/clientApi/data-scans\"}"

// mockFillingTableAPI is a data-scan API whose dry run fails with failBody for the first failedDryRuns calls, as for
// a scan table a job is still filling, and passes after that.
type mockFillingTableAPI struct {
	mu            sync.Mutex
	failBody      string
	failedDryRuns int
	dryRuns       int
	scan          *masthead.DataScan
}

func newMockFillingTableAPI(t *testing.T, failBody string, failedDryRuns int) *mockFillingTableAPI {
	t.Helper()
	api := &mockFillingTableAPI{failBody: failBody, failedDryRuns: failedDryRuns}
	server := httptest.NewServer(api)
	t.Cleanup(server.Close)
	t.Setenv(masthead.HostURLEnvVar, server.URL)
	interval := dataScanRowsRetryInterval
	dataScanRowsRetryInterval = time.Millisecond
	t.Cleanup(func() { dataScanRowsRetryInterval = interval })
	return api
}

func (m *mockFillingTableAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")

	id := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, "/clientApi/data-scans"), "/")
	switch {
	case r.Method == http.MethodPost && r.URL.Query().Get("dryRun") == "true":
		m.dryRuns++
		if m.dryRuns <= m.failedDryRuns {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(m.failBody))
			return
		}
		m.write(w, map[string]any{"summary": map[string]any{"table": "p.dq.orders"}, "scan": nil})
	case r.Method == http.MethodPost:
		var req masthead.DataScanCreateRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		m.scan = &masthead.DataScan{
			ID: 1, Name: req.Name, Project: "p", Table: &req.Table, Type: "ANALYSIS",
			Frequency: masthead.DataScanFrequencies[*req.Frequency], Schedule: masthead.DataScanFrequencyCrons[*req.Frequency],
			ScheduleTimezone: "UTC", ProcessDelayHours: 12, IsActive: true, Source: "API",
		}
		m.write(w, map[string]any{"scan": m.scan, "summary": map[string]any{"table": "p.dq.orders"}})
	case m.scan == nil || id != "1":
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	case r.Method == http.MethodGet:
		m.write(w, m.scan)
	case r.Method == http.MethodDelete:
		m.scan = nil
		m.write(w, map[string]any{})
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (m *mockFillingTableAPI) write(w http.ResponseWriter, v any) {
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(v)
}

const fillingTableConfig = providerConfig + `
resource "masthead_data_scan" "test" {
  name      = "Orders nulls"
  table     = "p.dq.orders"
  frequency = "DAILY"
}
`

// TestDataScanCreateWaitsForRows creates a scan whose table is empty on the first two dry runs: the create retries
// until the rows land.
func TestDataScanCreateWaitsForRows(t *testing.T) {
	api := newMockFillingTableAPI(t, emptyTableError, 2)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fillingTableConfig,
				Check:  resource.TestCheckResourceAttr("masthead_data_scan.test", "id", "1"),
			},
		},
	})
	if api.dryRuns != 3 {
		t.Fatalf("dry runs: %d, want 3 (two empty, one with rows)", api.dryRuns)
	}
}

// TestDataScanCreateFailsOnOtherError fails at once on any other 400 from the dry run.
func TestDataScanCreateFailsOnOtherError(t *testing.T) {
	api := newMockFillingTableAPI(t, `{"success":false,"error":"2 row(s) have NULL in table_reference, rule_name, `+
		`timestamp or value; Masthead would drop them.","path":"/clientApi/data-scans"}`, 5)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      fillingTableConfig,
				ExpectError: regexp.MustCompile(`row\(s\) have NULL in table_reference`),
			},
		},
	})
	if api.dryRuns != 1 {
		t.Fatalf("dry runs: %d, want 1", api.dryRuns)
	}
}
