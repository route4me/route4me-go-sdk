package routing

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
)

type destinationDetection struct {
	Visited  *bool `json:"is_visited,omitempty"`
	Departed *bool `json:"is_departed,omitempty"`
}

// SetDestinationDetectedVisited sets or clears the detected visit flag on the
// v4 address resource and returns the updated destination. The flag is sent
// as a JSON boolean, including false, independently of the departure flag.
func (s *Service) SetDestinationDetectedVisited(routeID string, destinationID int64, value bool) (*Address, error) {
	return s.updateDestinationDetection(routeID, destinationID, destinationDetection{Visited: &value})
}

// SetDestinationDetectedDeparted sets or clears the detected departure flag
// on the v4 address resource and returns the updated destination.
func (s *Service) SetDestinationDetectedDeparted(routeID string, destinationID int64, value bool) (*Address, error) {
	return s.updateDestinationDetection(routeID, destinationID, destinationDetection{Departed: &value})
}

func (s *Service) updateDestinationDetection(routeID string, id int64, flags destinationDetection) (*Address, error) {
	payload, err := json.Marshal(flags)
	if err != nil {
		return nil, err
	}
	body, err := s.routeAddressRequest(http.MethodPut, routeID, id, payload)
	if err != nil {
		return nil, err
	}
	var result *Address
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errors.New("routing: expected an updated destination object")
	}
	return result, nil
}

// DeleteDestinationByRouteID removes one destination via DELETE
// /api.v4/address.php with route_id and route_destination_id. It returns the
// server's deleted flag. DeleteAddress takes an optimization problem ID and
// RemoveRouteDestination uses the separate /api.v4/route.php endpoint.
func (s *Service) DeleteDestinationByRouteID(routeID string, destinationID int64) (bool, error) {
	body, err := s.routeAddressRequest(http.MethodDelete, routeID, destinationID, nil)
	if err != nil {
		return false, err
	}
	var result struct {
		Deleted *bool `json:"deleted"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return false, err
	}
	if result.Deleted == nil {
		return false, errors.New("routing: missing destination deletion status")
	}
	return *result.Deleted, nil
}

func (s *Service) routeAddressRequest(method, routeID string, id int64, payload []byte) ([]byte, error) {
	if routeID == "" {
		return nil, errors.New("routing: a route ID is required")
	}
	var body io.Reader
	if payload != nil {
		body = bytes.NewReader(payload)
	}
	req, err := http.NewRequest(method, s.Client.BaseURL+addressEndpoint, body)
	if err != nil {
		return nil, &stopStatusRequestError{cause: err}
	}
	req.GetBody = nil
	req.URL.RawQuery = url.Values{
		"api_key": {s.Client.APIKey}, "route_id": {routeID}, "route_destination_id": {strconv.FormatInt(id, 10)},
	}.Encode()
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return sendStopStatusRequest(s.Client.Client, req)
}
