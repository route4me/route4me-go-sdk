package telematics

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
)

// AccountVendorCredential retains a vendor's credential metadata as JSON.
// Published clients use different keys, including default/defaut and
// is_required/is_enabled; these are preserved without renaming or conflating
// them. Credential defaults and other returned values should not be logged.
type AccountVendorCredential map[string]json.RawMessage

// AccountVendor describes a vendor associated with a member's telematics
// account. It is separate from Vendor, the public catalog model. IDs and flags
// retain exact numeric text, including quoted numbers. Schema preserves the
// returned JSON representation rather than interpreting its contents.
type AccountVendor struct {
	ID          json.Number               `json:"id"`
	IsEnabled   *json.Number              `json:"is_enabled"`
	IsReadonly  *json.Number              `json:"is_readonly"`
	Name        string                    `json:"name"`
	Title       string                    `json:"title"`
	Icon        string                    `json:"icon"`
	Hint        string                    `json:"hint"`
	CreatedAt   *string                   `json:"created_at"`
	UpdatedAt   *string                   `json:"updated_at"`
	Schema      json.RawMessage           `json:"schema"`
	Credentials []AccountVendorCredential `json:"credentials"`
}

// GetVendorsInfo reads account-level vendor information with an existing member
// API token at GET /api.v4/telematics/vendors.php. The query contains only
// api_token, following the published cURL request; the configured API key is
// not sent. No vendor ID or connection token is required. The method reuses
// the configured HTTP client and the legacy connection error handling.
// It returns the bare array in response order; empty and null arrays remain
// distinct. TelematicsService.GetVendor remains the public catalog lookup.
func (s *ConnectionService) GetVendorsInfo(apiToken string) ([]AccountVendor, error) {
	if apiToken == "" {
		return nil, errors.New("telematics: API token is required")
	}
	request, err := http.NewRequest(http.MethodGet, s.Client.BaseURL+"/api.v4/telematics/vendors.php", nil)
	if err != nil {
		return nil, err
	}
	request.URL.RawQuery = url.Values{"api_token": {apiToken}}.Encode()
	var result []AccountVendor
	if err := doConnectionRequest(s.Client.Client, request, &result); err != nil {
		return nil, err
	}
	return result, nil
}
