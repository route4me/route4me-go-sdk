package routing

import (
	"encoding/json"
	"errors"
	"net/http"
)

// RouteListFilters contains the fields of the filters JSON object, such as
// route_id. Raw values preserve explicit nulls, zeros, arrays and exact numbers.
type RouteListFilters map[string]json.RawMessage

// RouteListQuery selects a single v5 route-list response. Nil query fields are
// omitted; non-nil pointers retain empty, false and zero values. Flags use 1/0.
// Filters is sent in the JSON body; all tagged fields are URL query parameters.
// A nil Filters omits the body property, while an empty map sends "filters":{}.
// For GetRoutesList, select IDs with Filters["route_id"]; RouteID is only a query
// parameter and is never silently copied into or used to overwrite Filters.
type RouteListQuery struct {
	Filters               RouteListFilters
	RouteID               *string `http:"route_id"`
	Directions            *bool   `http:"directions"`
	RoutePathOutput       *string `http:"route_path_output"`
	DeviceTrackingHistory *bool   `http:"device_tracking_history"`
	Limit                 *uint64 `http:"limit"`
	Offset                *uint64 `http:"offset"`
	StartDate             *string `http:"start_date"`
	EndDate               *string `http:"end_date"`
	UseTimezone           *bool   `http:"use_timezone"`
	Timezone              *string `http:"timezone"`
	UseCombinedTimestamp  *bool   `http:"use_combined_timestamp"`
	Original              *bool   `http:"original"`
	Notes                 *bool   `http:"notes"`
	OrderInventory        *bool   `http:"order_inventory"`
	Query                 *string `http:"query"`
	BundlingItems         *bool   `http:"bundling_items"`
	CompressPathPoints    *bool   `http:"compress_path_points"`
	Page                  *int64  `http:"page"`
	PerPage               *int64  `http:"per_page"`
}

type routeListRequest RouteListQuery

func (request *routeListRequest) MarshalJSON() ([]byte, error) {
	if request.Filters == nil {
		return []byte("{}"), nil
	}
	return json.Marshal(struct {
		Filters RouteListFilters `json:"filters"`
	}{Filters: request.Filters})
}

func newRouteListRequest(query *RouteListQuery) *routeListRequest {
	if query == nil {
		return &routeListRequest{}
	}
	// The client reads both query and body fields while building the HTTP
	// request. The transport receives only their independently encoded values.
	return (*routeListRequest)(query)
}

// RouteListPage retains the data array and pagination metadata returned by
// route-list endpoints. Raw retains the entire response including unfamiliar fields.
// Raw rows and metadata preserve nested values and exact numeric text.
type RouteListPage struct {
	Data  []json.RawMessage `json:"data"`
	Links json.RawMessage   `json:"links"`
	Meta  json.RawMessage   `json:"meta"`
	Raw   json.RawMessage   `json:"-"`
}

// GetRoutes reads the bare route array from POST /api/v5.0/routes. A nil query
// sends {} without filters. Empty arrays remain non-nil; JSON null returns nil.
// It retains row order and fields, without incrementing limit/offset or making
// follow-up requests. Existing legacy Service.GetTeamRoutes is unchanged.
func (s *V5Service) GetRoutes(query *RouteListQuery) ([]json.RawMessage, error) {
	var result []json.RawMessage
	if err := s.Client.Do(http.MethodPost, "/api/v5.0/routes", newRouteListRequest(query), &result); err != nil {
		return nil, err
	}
	return result, nil
}

// GetRoutesList reads one page from POST /api/v5.0/routes/list. A nil query sends
// {}. Links and metadata are returned without interpretation or follow-up calls.
// This is separate from the deprecated GET /routes/paginate endpoints.
func (s *V5Service) GetRoutesList(query *RouteListQuery) (*RouteListPage, error) {
	var raw json.RawMessage
	if err := s.Client.Do(http.MethodPost, "/api/v5.0/routes/list", newRouteListRequest(query), &raw); err != nil {
		return nil, err
	}
	return decodeRouteListPage(raw)
}

func decodeRouteListPage(raw json.RawMessage) (*RouteListPage, error) {
	var result *RouteListPage
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errors.New("routing: expected a route-list page object")
	}
	result.Raw = raw
	return result, nil
}
