package addressbook

import (
	"encoding/json"
	"net/http"

	"github.com/route4me/route4me-go-sdk"
)

// CustomField describes an address-book field available for filtering. Kind is
// static or dynamic; OperatorsExclude lists operators unavailable for the field.
type CustomField struct {
	Label            string   `json:"label"`
	Value            string   `json:"value"`
	Kind             string   `json:"kind"`
	Type             string   `json:"type"`
	OperatorsExclude []string `json:"operators_exclude"`
}

// GetCustomFields retrieves address-book field definitions from the v5 API.
// It unwraps the custom_fields array without changing its order. An empty array
// remains non-nil; an absent or null custom_fields value returns a nil slice.
func (s *V5Service) GetCustomFields() ([]CustomField, error) {
	body, status, err := s.Client.DoNoDecodeWithStatus(http.MethodGet, v5AddressesEndpoint+"/custom-fields", nil)
	if err != nil && err != route4me.InvalidStatusCode {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, &HTTPError{StatusCode: status, Body: body}
	}
	var response struct {
		CustomFields []CustomField `json:"custom_fields"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, err
	}
	return response.CustomFields, nil
}
