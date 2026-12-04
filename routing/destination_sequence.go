package routing

import (
	"errors"
	"net/http"
)

// DestinationSequence sets the position of an existing route destination.
type DestinationSequence struct {
	RouteDestinationID int64 `json:"route_destination_id"`
	SequenceNo         int   `json:"sequence_no"`
}

// SetDestinationSequence updates the supplied destination positions on a route
// and returns the updated route. The caller controls each sequence number.
func (s *Service) SetDestinationSequence(routeID string, positions []DestinationSequence) (*Route, error) {
	if routeID == "" || len(positions) == 0 {
		return nil, errors.New("a route ID and at least one destination position are required")
	}
	request := struct {
		RouteID   string                `http:"route_id" json:"-"`
		Addresses []DestinationSequence `json:"addresses"`
	}{RouteID: routeID, Addresses: positions}
	var route Route
	if err := s.Client.Do(http.MethodPut, routeEndpoint, &request, &route); err != nil {
		return nil, err
	}
	return &route, nil
}
