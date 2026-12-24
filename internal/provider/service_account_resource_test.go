package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	masthead "github.com/masthead-data/terraform-provider-masthead/internal/client"
)

const testServiceAccountEmail = "reporting@example-project.iam.gserviceaccount.com"

// mockServiceAccountAPI is an in-memory stand-in for the Masthead service account endpoints. Like the API, it registers
// accounts enabled, refuses a registered email with a 409, and refuses an update without both flags.
type mockServiceAccountAPI struct {
	mu       sync.Mutex
	accounts map[string]masthead.ServiceAccount
	nextID   int
}

func newMockServiceAccountAPI(t *testing.T) *mockServiceAccountAPI {
	t.Helper()
	api := &mockServiceAccountAPI{accounts: map[string]masthead.ServiceAccount{}}
	server := httptest.NewServer(api)
	t.Cleanup(server.Close)
	t.Setenv(masthead.HostURLEnvVar, server.URL)
	return api
}

func (m *mockServiceAccountAPI) removeAll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.accounts = map[string]masthead.ServiceAccount{}
}

func (m *mockServiceAccountAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")

	id := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, "/clientApi/service-accounts"), "/")

	switch {
	case r.Method == http.MethodGet && id == "list":
		values := make([]masthead.ServiceAccount, 0, len(m.accounts))
		for _, a := range m.accounts {
			values = append(values, a)
		}
		m.write(w, http.StatusOK, map[string]any{"values": values})
	case r.Method == http.MethodPost && id == "":
		var body masthead.ServiceAccountCreateRequest
		_ = json.NewDecoder(r.Body).Decode(&body)
		for _, a := range m.accounts {
			if a.Email == body.Email {
				m.write(w, http.StatusConflict, map[string]any{"message": "This service account is already registered"})
				return
			}
		}
		m.nextID++
		account := masthead.ServiceAccount{
			ID:          fmt.Sprintf("account-%d", m.nextID),
			Email:       body.Email,
			Description: body.Description,
			ReadOnly:    body.ReadOnly,
			Enabled:     true,
		}
		m.accounts[account.ID] = account
		m.write(w, http.StatusOK, map[string]any{"value": account})
	case r.Method == http.MethodPut:
		var body struct {
			Description *string `json:"description"`
			ReadOnly    *bool   `json:"readOnly"`
			Enabled     *bool   `json:"enabled"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		account, ok := m.accounts[id]
		if !ok || body.ReadOnly == nil || body.Enabled == nil {
			m.write(w, http.StatusBadRequest, map[string]any{"message": "bad request"})
			return
		}
		account.Description, account.ReadOnly, account.Enabled = body.Description, *body.ReadOnly, *body.Enabled
		m.accounts[id] = account
		m.write(w, http.StatusOK, map[string]any{"value": account})
	case r.Method == http.MethodDelete:
		_, ok := m.accounts[id]
		delete(m.accounts, id)
		m.write(w, http.StatusOK, map[string]any{"success": ok})
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (m *mockServiceAccountAPI) write(w http.ResponseWriter, status int, v any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func serviceAccountConfig(attributes string) string {
	return providerConfig + fmt.Sprintf(`
resource "masthead_service_account" "test" {
  email = %q
  %s
}
`, testServiceAccountEmail, attributes)
}

func TestServiceAccountResource(t *testing.T) {
	const name = "masthead_service_account.test"
	api := newMockServiceAccountAPI(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: serviceAccountConfig(""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(name, "id", "account-1"),
					resource.TestCheckResourceAttr(name, "read_only", "true"),
					resource.TestCheckResourceAttr(name, "enabled", "true"),
					resource.TestCheckNoResourceAttr(name, "description"),
				),
			},
			{
				// Same ID after the change: an in-place update, not a replacement.
				Config: serviceAccountConfig("description = \"Weekly report\"\n  read_only = false"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(name, "id", "account-1"),
					resource.TestCheckResourceAttr(name, "read_only", "false"),
					resource.TestCheckResourceAttr(name, "enabled", "true"),
					resource.TestCheckResourceAttr(name, "description", "Weekly report"),
				),
			},
			{
				ResourceName:                         name,
				ImportState:                          true,
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "email",
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					return testServiceAccountEmail, nil
				},
			},
			{
				// Removed in the app: the next apply registers the account again. It is created disabled in two calls.
				PreConfig: api.removeAll,
				Config:    serviceAccountConfig("enabled = false"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(name, "id", "account-2"),
					resource.TestCheckResourceAttr(name, "read_only", "true"),
					resource.TestCheckResourceAttr(name, "enabled", "false"),
				),
			},
		},
	})
}

func TestServiceAccountResourceAlreadyRegistered(t *testing.T) {
	api := newMockServiceAccountAPI(t)
	api.accounts["existing"] = masthead.ServiceAccount{ID: "existing", Email: testServiceAccountEmail, Enabled: true}

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config:      serviceAccountConfig(""),
			ExpectError: regexp.MustCompile("already registered"),
		}},
	})
}
