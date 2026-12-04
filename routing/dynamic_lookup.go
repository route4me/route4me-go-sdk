package routing

import (
	"encoding/json"
	"errors"
	"net/http"
)

// DynamicInsertRequest selects candidate routes for a new destination.
// Latitude and Longitude are always sent, including zero. Use ScheduledFor or
// RouteIDs to select routes; nil or empty RouteIDs are omitted. Optional numeric
// pointers distinguish omitted server defaults from explicit zero. InsertMode
// supports optimal_anywhere, optimal_after_last_visited, end_of_route and
// beginning_of_route; RecommendBy supports distance and duration. Empty strings
// are omitted. The service validates the supplied selection and options.
type DynamicInsertRequest struct {
	Latitude                  float64  `json:"lat"`
	Longitude                 float64  `json:"lng"`
	ScheduledFor              string   `json:"scheduled_for,omitempty"`
	RouteIDs                  []string `json:"route_ids,omitempty"`
	InsertMode                string   `json:"insert_mode,omitempty"`
	LookupResultsLimit        *int64   `json:"lookup_results_limit,omitempty"`
	RecommendBy               string   `json:"recommend_by,omitempty"`
	MaxIncreasePercentAllowed *float64 `json:"max_increase_percent_allowed,omitempty"`
}

// DynamicInsertMatchedRoute describes a candidate and its predicted changes.
// Numeric tokens retain their exact precision. Missing or null numeric fields
// are nil, separately from explicit zero. Results retain the server's order.
type DynamicInsertMatchedRoute struct {
	RouteName                      string       `json:"route_name"`
	RouteID                        string       `json:"route_id"`
	RecommendedInsertionStopNumber *json.Number `json:"recommended_insertion_stop_number"`
	OldDistance                    *json.Number `json:"old_distance"`
	NewDistance                    *json.Number `json:"new_distance"`
	OldTime                        *json.Number `json:"old_time"`
	NewTime                        *json.Number `json:"new_time"`
	PercentageDistanceIncrease     *json.Number `json:"percentage_distance_increase"`
	PercentageTimeIncrease         *json.Number `json:"percentage_time_increase"`
	TimeViolation                  *json.Number `json:"time_violation"`
}

// LookupRoutesForNewDestination predicts insertion positions and time/distance
// changes with POST /api/v5.0/routes/lookup-for-new-destination. It does not insert
// a stop or change a route. It submits one lookup using the configured client
// and its redirect policy, without starting or polling an asynchronous job.
// An empty array is non-nil;
// a JSON null response is nil. A nil request is rejected before transport.
func (s *V5Service) LookupRoutesForNewDestination(request *DynamicInsertRequest) ([]DynamicInsertMatchedRoute, error) {
	if request == nil {
		return nil, errors.New("routing: dynamic insertion lookup requires a request")
	}
	var result []DynamicInsertMatchedRoute
	if err := s.Client.Do(http.MethodPost, "/api/v5.0/routes/lookup-for-new-destination", request, &result); err != nil {
		return nil, err
	}
	return result, nil
}
