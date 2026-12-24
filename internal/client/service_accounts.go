package masthead

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// ListServiceAccounts returns every service account registered for the tenant.
func (c *Client) ListServiceAccounts() ([]ServiceAccount, error) {
	req, err := http.NewRequest("GET", fmt.Sprintf("%s/clientApi/service-accounts/list", c.HostURL), nil)
	if err != nil {
		return nil, err
	}

	body, err := c.doRequest(req)
	if err != nil {
		return nil, err
	}

	response := ServiceAccountListResponse{}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, err
	}

	return response.ServiceAccounts, nil
}

// CreateServiceAccount registers a service account. The API registers it enabled.
func (c *Client) CreateServiceAccount(account ServiceAccountCreateRequest) (*ServiceAccount, error) {
	return c.writeServiceAccount("POST", fmt.Sprintf("%s/clientApi/service-accounts", c.HostURL), account)
}

// UpdateServiceAccount changes a service account by ID.
func (c *Client) UpdateServiceAccount(id string, account ServiceAccountUpdateRequest) (*ServiceAccount, error) {
	return c.writeServiceAccount("PUT", fmt.Sprintf("%s/clientApi/service-accounts/%s", c.HostURL, id), account)
}

func (c *Client) writeServiceAccount(method, url string, account any) (*ServiceAccount, error) {
	rb, err := json.Marshal(account)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequest(method, url, strings.NewReader(string(rb)))
	if err != nil {
		return nil, err
	}

	body, err := c.doRequest(req)
	if err != nil {
		return nil, err
	}

	response := ServiceAccountResponse{}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, err
	}
	if response.ServiceAccount.ID == "" {
		return nil, ErrEmptyValue
	}

	return &response.ServiceAccount, nil
}

// DeleteServiceAccount removes a service account by ID.
func (c *Client) DeleteServiceAccount(id string) error {
	req, err := http.NewRequest("DELETE", fmt.Sprintf("%s/clientApi/service-accounts/%s", c.HostURL, id), nil)
	if err != nil {
		return err
	}

	body, err := c.doRequest(req)
	if err != nil {
		return err
	}

	response := SuccessResponse{}
	if err := json.Unmarshal(body, &response); err != nil {
		return err
	}
	if !response.Success {
		return fmt.Errorf("the API couldn't remove service account %s", id)
	}

	return nil
}
