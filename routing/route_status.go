package routing

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

// RouteStatusBaseURL is the published API v5 route-status host.
const RouteStatusBaseURL = "https://wh.route4me.com/modules"

const routeStatusEndpoint = "/api/v5.0/route-status"

// RouteStatusService reads v5 status/history and updates route and stop statuses. It is separate
// from Service.GetRoute, which retrieves route details from the legacy v4 API.
type RouteStatusService struct {
	Client *route4me.Client
}

// NewRouteStatusService creates a service with the published host and default timeout.
func NewRouteStatusService(apiKey string) *RouteStatusService {
	return NewRouteStatusServiceWithOptions(apiKey, route4me.DefaultTimeout, RouteStatusBaseURL)
}

// NewRouteStatusServiceWithOptions uses the supplied timeout and base URL.
func NewRouteStatusServiceWithOptions(apiKey string, timeout time.Duration, baseURL string) *RouteStatusService {
	return &RouteStatusService{Client: route4me.NewClientWithOptions(apiKey, timeout, baseURL)}
}

// RouteStatus contains the current status of a route. Status remains a string
// so unfamiliar API values are retained. Coordinates preserve their numeric
// precision; timestamps are Unix seconds. Nil numeric fields represent missing
// or null values, separately from an explicit zero.
type RouteStatus struct {
	RouteID               string       `json:"route_id"`
	OptimizationProblemID string       `json:"optimization_problem_id"`
	Status                string       `json:"status"`
	Latitude              *json.Number `json:"lat"`
	Longitude             *json.Number `json:"lng"`
	PlannedAt             *int64       `json:"planned_at"`
	StartedAt             *int64       `json:"started_at"`
	PausedAt              *int64       `json:"paused_at"`
	CompletedAt           *int64       `json:"completed_at"`
}

// RouteStatusEvent is one entry in a route's status history. Timestamp and
// RollbackTimestamp are Unix seconds. Nullable numeric fields retain explicit
// zero values, and MemberID is decoded without floating-point conversion.
type RouteStatusEvent struct {
	ID                string       `json:"route_status_history_id"`
	RouteID           string       `json:"route_id"`
	MemberID          *int64       `json:"member_id"`
	Status            string       `json:"status"`
	Latitude          *json.Number `json:"lat"`
	Longitude         *json.Number `json:"lng"`
	Timestamp         *int64       `json:"timestamp"`
	RollbackTimestamp *int64       `json:"rollback_timestamp"`
}

// RouteStatusHTTPError retains an unexpected route-status response. Its error
// message includes the HTTP status without printing the response body.
type RouteStatusHTTPError struct {
	StatusCode int
	Body       []byte
}

func (err *RouteStatusHTTPError) Error() string {
	return fmt.Sprintf("routing: route status HTTP status %d", err.StatusCode)
}

func (err *RouteStatusHTTPError) Unwrap() error { return route4me.InvalidStatusCode }

func routeStatusPath(routeID string) (string, error) {
	if routeID == "" || routeID == "." || routeID == ".." {
		return "", errors.New("routing: a route ID is required for status lookup")
	}
	return routeStatusEndpoint + "/" + url.PathEscape(routeID), nil
}

func (s *RouteStatusService) read(path string, query interface{}) ([]byte, error) {
	body, status, err := s.Client.DoNoDecodeWithStatus(http.MethodGet, path, query)
	if err != nil && err != route4me.InvalidStatusCode {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, &RouteStatusHTTPError{StatusCode: status, Body: body}
	}
	return body, nil
}

// Get retrieves the current status using the route ID as one escaped path
// segment. It does not request legacy v4 route details or change route status.
func (s *RouteStatusService) Get(routeID string) (*RouteStatus, error) {
	path, err := routeStatusPath(routeID)
	if err != nil {
		return nil, err
	}
	body, err := s.read(path, nil)
	if err != nil {
		return nil, err
	}
	var result *RouteStatus
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errors.New("routing: expected a route status object")
	}
	return result, nil
}

// GetHistory retrieves the data array from one status-history response, in
// server order, without filters or follow-up requests. An empty array remains
// non-nil; a missing or null data field returns nil. It does not roll back or
// otherwise modify route status.
func (s *RouteStatusService) GetHistory(routeID string) ([]RouteStatusEvent, error) {
	return s.GetHistoryWithOptions(routeID, nil)
}

// RouteStatusHistoryOptions selects the order and time window for status
// history. Start and End are Unix timestamps in seconds. Nil fields are omitted.
type RouteStatusHistoryOptions struct {
	OrderBy *string `http:"order_by"`
	Start   *int64  `http:"start"`
	End     *int64  `http:"end"`
}

// GetHistoryWithOptions reads one history response with the supplied filters.
// Results retain the server's order. Nil options use the same request as GetHistory.
func (s *RouteStatusService) GetHistoryWithOptions(routeID string, options *RouteStatusHistoryOptions) ([]RouteStatusEvent, error) {
	path, err := routeStatusPath(routeID)
	if err != nil {
		return nil, err
	}
	var query interface{}
	if options != nil {
		query = options
	}
	body, err := s.read(path+"/history", query)
	if err != nil {
		return nil, err
	}
	var result *struct {
		Data []RouteStatusEvent `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errors.New("routing: expected a route status history object")
	}
	return result.Data, nil
}
