package addressbook

import (
	"encoding/json"
	"errors"
	"net/http"
)

const locationListEndpoint = "/api/v5.0/address-book/locations/list"

// LocationListFilters preserves the location filter object's JSON values.
// Published keys include search_query and view_mode (strings), address_id and
// member_id (integer arrays), location_type_id and facility_ids (string arrays),
// is_depot and is_external (boolean arrays), bounding_box (an object), and
// selected_areas (an array). Raw values preserve precise numbers and nulls.
// The server interprets filter semantics; the client does not invent defaults.
type LocationListFilters map[string]json.RawMessage

// LocationListRequest supplies the shared POST body for location list and
// combined-list reads. A nil request is rejected; an empty request sends {}.
// Nil fields are omitted. Non-nil pointers preserve zero and empty values;
// pointers to nil slices/maps encode null. SelectedAreas retains the reference
// SDK's open JSON shape: nil omits it, while explicit JSON null is sent as null.
type LocationListRequest struct {
	Filters        *LocationListFilters `json:"filters,omitempty"`
	SelectedAreas  json.RawMessage      `json:"selected_areas,omitempty"`
	OrderBy        *[][]string          `json:"order_by,omitempty"`
	Page           *int64               `json:"page,omitempty"`
	PerPage        *int64               `json:"per_page,omitempty"`
	GroupBy        *string              `json:"group_by,omitempty"`
	SelectedFields *[]string            `json:"selected_fields,omitempty"`
}

// LocationFields preserves a location row, including projected or unknown
// fields. The published rows include address_id, lat, lng, address_1 and
// address_alias. Combined rows may also contain external-connection fields.
// Raw response data can contain account details and should not be logged.
type LocationFields map[string]json.RawMessage

// LocationListResult is the bare list response, distinct from the combined
// response's data envelope. Raw retains the entire response and unknown fields.
type LocationListResult struct {
	Items           []LocationFields `json:"items"`
	TotalItemsCount *json.Number     `json:"total_items_count"`
	Raw             json.RawMessage  `json:"-"`
}

// LocationCombinedData retains the combined page's rows and metadata. Open
// grouping, sorting, filtering and column structures remain raw JSON to avoid
// discarding values or coercing numbers. No navigation metadata is followed.
type LocationCombinedData struct {
	Items                         []LocationFields `json:"items"`
	CurrentPageIndex              *json.Number     `json:"current_page_index"`
	TotalItemsCount               *json.Number     `json:"total_items_count"`
	GroupsSubtotals               json.RawMessage  `json:"groups_subtotals"`
	ExtendedGroupsSubtotals       json.RawMessage  `json:"extended_groups_subtotals"`
	GroupBy                       *string          `json:"group_by"`
	CurrentSorting                json.RawMessage  `json:"current_sorting"`
	CurrentFilterData             json.RawMessage  `json:"current_filter_data"`
	Totals                        json.RawMessage  `json:"totals"`
	Columns                       json.RawMessage  `json:"columns"`
	ColumnsConfiguratorKey        *string          `json:"columns_configurator_key"`
	ColumnsConfiguratorRouteNames json.RawMessage  `json:"columns_configurator_route_names"`
}

// LocationCombinedResult keeps the data and config objects separate. Raw
// retains the full response, including additional configuration and metadata.
type LocationCombinedResult struct {
	Data   *LocationCombinedData `json:"data"`
	Config json.RawMessage       `json:"config"`
	Raw    json.RawMessage       `json:"-"`
}

// GetLocationsList submits one POST to /address-book/locations/list. It returns
// one page without retrying or following redirects or pagination links.
func (s *V5Service) GetLocationsList(input *LocationListRequest) (*LocationListResult, error) {
	body, err := s.locationListBody(locationListEndpoint, input)
	if err != nil {
		return nil, err
	}
	var result *LocationListResult
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, &locationListError{cause: err}
	}
	if result == nil {
		return nil, errors.New("addressbook: expected a location-list object")
	}
	result.Raw = body
	return result, nil
}

// GetLocationsCombined submits one POST to /address-book/locations/list/combined.
// The reference manager's alias delegates to this same POST; it is not a GET
// endpoint. The result retains the data page and separate config without
// automatically retrieving other pages or interpreting grouping totals.
func (s *V5Service) GetLocationsCombined(input *LocationListRequest) (*LocationCombinedResult, error) {
	body, err := s.locationListBody(locationListEndpoint+"/combined", input)
	if err != nil {
		return nil, err
	}
	var result *LocationCombinedResult
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, &locationListError{cause: err}
	}
	if result == nil {
		return nil, errors.New("addressbook: expected a combined-location object")
	}
	result.Raw = body
	return result, nil
}

type locationListError struct{ cause error }

func (err *locationListError) Error() string { return "addressbook: location-list request failed" }
func (err *locationListError) Unwrap() error { return err.cause }
func (err *locationListError) Timeout() bool {
	var timeout interface{ Timeout() bool }
	return errors.As(err.cause, &timeout) && timeout.Timeout()
}

func (s *V5Service) locationListBody(path string, input *LocationListRequest) ([]byte, error) {
	if input == nil {
		return nil, errors.New("addressbook: a location-list request is required")
	}
	// The location-type helper has the same canonical host, api_key-only query,
	// JSON body, copied HTTP client and generic 2xx/error handling as these reads.
	body, err := s.locationTypeRequest(http.MethodPost, path, input)
	if err != nil {
		return nil, &locationListError{cause: err}
	}
	return body, nil
}
