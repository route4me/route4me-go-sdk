package routing

import (
	"errors"
	"net/http"
)

// RouteDirections contains the route-level directions and geometry returned
// when a single v4 route is requested with directions enabled.
type RouteDirections struct {
	ID         string       `json:"route_id"`
	Directions []Direction  `json:"directions"`
	Path       []PathToNext `json:"path"`
}

// GetRouteDirections requests directions for the selected route. It accepts
// the same route ID and travel options as GetRoute.
func (s *Service) GetRouteDirections(query *RouteQuery) (*RouteDirections, error) {
	if query == nil || query.ID == "" {
		return nil, errors.New("routing: route ID is required for directions")
	}
	request := *query
	request.Directions = true
	result := &RouteDirections{}
	if err := s.Client.Do(http.MethodGet, routeEndpoint, &request, result); err != nil {
		return nil, err
	}
	return result, nil
}
