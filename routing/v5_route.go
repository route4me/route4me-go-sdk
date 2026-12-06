package routing

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/route4me/route4me-go-sdk/utils"
)

// V5RouteDetail retains the v5 GET envelope and its route object separately.
// Data is nil when absent and contains JSON null when explicitly null. Raw
// retains the complete envelope. Raw JSON preserves extended route fields,
// exact numbers, and alternate flag encodings without changing the v4 Route.
type V5RouteDetail struct {
	Data json.RawMessage `json:"data"`
	Raw  json.RawMessage `json:"-"`
}

// V5RouteUpdateQuery contains the query fields from RouteParametersQuery.
// An empty RouteID is omitted. Nil pointers omit fields; pointers preserve explicit
// false, zero and empty values. Boolean query flags use numeric 1/0. Query
// fields are never inserted into or inferred from the caller's JSON body.
type V5RouteUpdateQuery struct {
	RouteID               string  `http:"route_id"`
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
	Remaining             *bool   `http:"remaining"`
	Query                 *string `http:"query"`
	Reoptimize            *bool   `http:"reoptimize"`
	DisableOptimization   *bool   `http:"disable_optimization"`
	Optimize              *string `http:"optimize"`
	RecomputeDirections   *bool   `http:"recompute_directions"`
	ResponseFormat        *string `http:"response_format"`
	RouteDestinationID    *int64  `http:"route_destination_id"`
	Redirect              *bool   `http:"redirect"`
	BundlingItems         *bool   `http:"bundling_items"`
	CompressPathPoints    *bool   `http:"compress_path_points"`
	Page                  *int64  `http:"page"`
	PerPage               *int64  `http:"per_page"`
}

// GetRoute sends one bodyless GET /api/v5.0/routes/{route_id} using the configured
// v5 base. The ID is escaped as one path segment. This reads the documented data
// envelope, not the v4 bare route or the separate webapi route-list resource.
func (s *V5Service) GetRoute(routeID string) (*V5RouteDetail, error) {
	path, err := routeIDPath("/api/v5.0/routes", routeID)
	if err != nil {
		return nil, err
	}
	body, err := s.v5JSONRequest(http.MethodGet, path, nil, nil)
	if err != nil {
		return nil, &v5RouteError{err}
	}
	// The only decoded field is a RawMessage. Unmarshal validates the entire
	// envelope, including unknown fields, while copying the selected value.
	result := &V5RouteDetail{}
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 || trimmed[0] != '{' || json.Unmarshal(body, result) != nil {
		return nil, errors.New("routing: expected a v5 route envelope object")
	}
	// The decoder has already validated the nested value and stripped its
	// surrounding whitespace. The only valid JSON token starting with n is null.
	if len(result.Data) != 0 && result.Data[0] != '{' && result.Data[0] != 'n' {
		return nil, errors.New("routing: expected a route object in data")
	}
	result.Raw = body
	return result, nil
}

// UpdateRoute sends one PUT /api/v5.0/routes and returns the bare route JSON.
// The body must be an object. Documented members include parameters, addresses,
// depots, filters, approved_for_execution, unlink_from_master_optimization and
// custom_data. Raw JSON preserves omitted fields, explicit false/zero/empty
// values, exact IDs and ID-only destination entries. Callers may marshal the
// existing RouteParameters or Address types when their omission rules suit the
// update. The SDK copies the body before transport and adds no body defaults.
// A nil query sends no query options. Route selection is left to the supplied
// route_id query and/or filters body fields and the API's validation; neither
// is inferred from or copied into the other.
// The configured host/client is preserved, redirects are refused, and no
// fallback or follow-up request is made, even when Redirect is explicitly set.
// This implements the .NET API v5 operation, not the separate /webapi variant.
func (s *V5Service) UpdateRoute(query *V5RouteUpdateQuery, body json.RawMessage) (json.RawMessage, error) {
	if !isJSONObject(body) {
		return nil, errors.New("routing: an update JSON object is required")
	}
	if query == nil {
		query = &V5RouteUpdateQuery{}
	}
	values := utils.StructToURLValues("http", query)
	response, err := s.v5JSONRequest(http.MethodPut, "/api/v5.0/routes", values, append([]byte(nil), body...))
	if err != nil {
		return nil, &v5RouteError{err}
	}
	if !isJSONObject(response) {
		return nil, errors.New("routing: expected an updated v5 route object")
	}
	return response, nil
}

type v5RouteError struct{ cause error }

func (err *v5RouteError) Error() string { return "routing: v5 route request failed" }
func (err *v5RouteError) Unwrap() error { return err.cause }
func (err *v5RouteError) Timeout() bool {
	var timeout interface{ Timeout() bool }
	return errors.As(err.cause, &timeout) && timeout.Timeout()
}
