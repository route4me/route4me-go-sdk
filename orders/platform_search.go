package orders

import (
	"encoding/json"
	"errors"
	"net/http"
)

// PlatformSearchFields is the JSON-object payload for Orders Platform search.
// Keys and values are sent unchanged in meaning, retaining explicit zero,
// false, null, arrays and nested criteria. A non-nil empty map sends {}.
// Reference SDKs expose different sorting/field-map representations; this type
// does not rename or coerce them. Use the representation required by your API.
type PlatformSearchFields map[string]json.RawMessage

// PlatformSearchOptions supplies the optional organization API key documented
// by the .NET search request. Nil omits it; a non-nil pointer sends its value.
type PlatformSearchOptions struct {
	OrganizationAPIKey *string
}

// PlatformSearchPage retains one response's ordered rows, projected field names
// and exact optional total. Rows retain both object and positional-array forms.
// Missing/null total is nil, while explicit zero remains present.
type PlatformSearchPage struct {
	Results []json.RawMessage `json:"results"`
	Fields  []string          `json:"fields"`
	Total   *json.Number      `json:"total"`
}

type platformSearchRequest struct {
	Fields             PlatformSearchFields
	OrganizationAPIKey *string `http:"organization_api_key"`
}

func (request *platformSearchRequest) MarshalJSON() ([]byte, error) {
	return json.Marshal(request.Fields)
}

// SearchPlatformOrders posts criteria to /api/v5.0/orders-platform and returns
// one response. It does not increment offsets or follow any pages automatically.
// A nil payload is rejected; an explicit empty object is allowed.
func (s *V5Service) SearchPlatformOrders(fields PlatformSearchFields, options *PlatformSearchOptions) (*PlatformSearchPage, error) {
	if fields == nil {
		return nil, errors.New("orders: platform search fields are required")
	}
	request := &platformSearchRequest{Fields: fields}
	if options != nil {
		request.OrganizationAPIKey = options.OrganizationAPIKey
	}
	var response *PlatformSearchPage
	if err := s.Client.Do(http.MethodPost, "/api/v5.0/orders-platform", request, &response); err != nil {
		return nil, err
	}
	if response == nil {
		return nil, errors.New("orders: expected a platform search response object")
	}
	return response, nil
}
