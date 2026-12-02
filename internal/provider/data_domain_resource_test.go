package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	masthead "github.com/masthead-data/terraform-provider-masthead/internal/client"
)

// mockDomainAPI is an in-memory stand-in for the Masthead data-domain endpoints, so the provider can be exercised
// end to end through Terraform (plan, apply, refresh, import, destroy) without credentials.
type mockDomainAPI struct {
	mu      sync.Mutex
	domains map[string]masthead.DataDomain
	nextID  int
}

func newMockDomainAPI(t *testing.T) *httptest.Server {
	t.Helper()
	api := &mockDomainAPI{domains: map[string]masthead.DataDomain{}}
	server := httptest.NewServer(api)
	t.Cleanup(server.Close)
	t.Setenv(masthead.HostURLEnvVar, server.URL)
	return server
}

// apiDomain is the wire shape: requests carry slackChannelName, responses return the resolved slackChannel.
func (m *mockDomainAPI) toResponse(d masthead.DataDomain) masthead.DataDomain {
	if d.SlackChannelName != "" {
		d.SlackChannel = masthead.SlackChannel{Name: d.SlackChannelName, ID: "C-" + d.SlackChannelName}
	}
	d.SlackChannelName = ""
	return d
}

func (m *mockDomainAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")

	if r.Header.Get("X-API-TOKEN") == "" {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"message":"missing token"}`))
		return
	}

	const prefix = "/clientApi/data-domain"
	id := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, prefix), "/")

	switch {
	case r.Method == http.MethodGet && id == "list":
		values := make([]masthead.DataDomain, 0, len(m.domains))
		for _, d := range m.domains {
			values = append(values, m.toResponse(d))
		}
		m.write(w, map[string]any{"values": values, "pagination": map[string]int{"total": len(values), "page": 1}})
	case r.Method == http.MethodPost && id == "":
		var d masthead.DataDomain
		if err := json.NewDecoder(r.Body).Decode(&d); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		m.nextID++
		d.UUID = fmt.Sprintf("domain-%d", m.nextID)
		m.domains[d.UUID] = d
		m.write(w, map[string]any{"value": m.toResponse(d)})
	case r.Method == http.MethodGet:
		d, ok := m.domains[id]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"not found"}`))
			return
		}
		m.write(w, map[string]any{"value": m.toResponse(d)})
	case r.Method == http.MethodPut:
		if _, ok := m.domains[id]; !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var d masthead.DataDomain
		if err := json.NewDecoder(r.Body).Decode(&d); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		d.UUID = id
		m.domains[id] = d
		m.write(w, map[string]any{"value": m.toResponse(d)})
	case r.Method == http.MethodDelete:
		delete(m.domains, id)
		m.write(w, map[string]any{})
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (m *mockDomainAPI) write(w http.ResponseWriter, v any) {
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(v)
}

func domainConfig(name, slack string) string {
	return providerConfig + fmt.Sprintf(`
resource "masthead_data_domain" "test" {
  name               = %q
  email              = "finance-data@example.com"
  slack_channel_name = %q
}
`, name, slack)
}

// TestDataDomainResource runs the provider through Terraform itself (gRPC plugin protocol, plugin framework, plan
// modifiers, import) against the mock API: create, update in place, import, destroy. It needs a terraform binary on
// PATH but no Masthead credentials, so it runs in CI and catches dependency bumps that break the provider at runtime.
func TestDataDomainResource(t *testing.T) {
	newMockDomainAPI(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: domainConfig("Finance", "finance-data-alerts"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("masthead_data_domain.test", "uuid", "domain-1"),
					resource.TestCheckResourceAttr("masthead_data_domain.test", "name", "Finance"),
					resource.TestCheckResourceAttr("masthead_data_domain.test", "slack_channel_name", "finance-data-alerts"),
				),
			},
			{
				// Same UUID after the change: an in-place update, not a replacement.
				Config: domainConfig("Finance & Accounting", "finance-data-alerts"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("masthead_data_domain.test", "uuid", "domain-1"),
					resource.TestCheckResourceAttr("masthead_data_domain.test", "name", "Finance & Accounting"),
				),
			},
			{
				ResourceName:                         "masthead_data_domain.test",
				ImportState:                          true,
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "uuid",
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					return s.RootModule().Resources["masthead_data_domain.test"].Primary.Attributes["uuid"], nil
				},
			},
		},
	})
}
