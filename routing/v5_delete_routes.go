package routing

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
)

// V5DeletedRoutes holds the acknowledgment from the v5 route deletion API.
// Async is nil if the response omits it. A true value indicates that the API
// accepted asynchronous work; the SDK does not poll for completion.
type V5DeletedRoutes struct {
	DeletedRoutes
	Async *bool `json:"async,omitempty"`
}

// DeleteRoutes submits one DELETE /api/v5.0/routes/delete on the v5 host.
// IDs are sent in input order, including duplicates, as one comma-separated
// route_id query value. Each argument must be one nonempty ID without commas.
func (s *V5Service) DeleteRoutes(routeIDs ...string) (*V5DeletedRoutes, error) {
	if len(routeIDs) == 0 {
		return nil, errors.New("routing: at least one route ID is required")
	}
	for _, id := range routeIDs {
		if id == "" || strings.Contains(id, ",") {
			return nil, errors.New("routing: each route ID must be nonempty and contain no comma")
		}
	}
	query := url.Values{"route_id": {strings.Join(routeIDs, ",")}}
	body, err := s.v5JSONRequest(http.MethodDelete, "/api/v5.0/routes/delete", query, nil)
	if err != nil {
		return nil, err
	}
	var result *V5DeletedRoutes
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errors.New("routing: expected a route deletion acknowledgment")
	}
	return result, nil
}
