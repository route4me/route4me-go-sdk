package vehicles

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"github.com/route4me/route4me-go-sdk"
)

const v5VehiclesEndpoint = "/api/v5.0/vehicles"

// HTTPError retains an unexpected v5 vehicle response for caller inspection.
type HTTPError struct {
	StatusCode int
	Body       []byte
}

func (err *HTTPError) Error() string { return fmt.Sprintf("vehicles: HTTP status %d", err.StatusCode) }
func (err *HTTPError) Unwrap() error { return route4me.InvalidStatusCode }

func (s *V5Service) vehicleRequest(method, endpoint string, input, output interface{}) error {
	body, status, err := s.Client.DoNoDecodeWithStatus(method, endpoint, input)
	if err != nil && err != route4me.InvalidStatusCode {
		return err
	}
	if status != http.StatusOK {
		return &HTTPError{StatusCode: status, Body: body}
	}
	return json.Unmarshal(body, output)
}

func v5VehiclePath(id string) (string, error) {
	if id == "" || id == "." || id == ".." {
		return "", errors.New("vehicles: a vehicle ID is required")
	}
	return v5VehiclesEndpoint + "/" + url.PathEscape(id), nil
}

// List retrieves the v5 results list, optionally filtered by scope or search.
// This is separate from Service.GetVehicles and the paginated vehicle API.
func (s *V5Service) List(query *V5VehicleQuery) ([]V5Vehicle, error) {
	var input interface{}
	if query != nil {
		input = query
	}
	var response struct {
		Results []V5Vehicle `json:"results"`
	}
	if err := s.vehicleRequest(http.MethodGet, v5VehiclesEndpoint, input, &response); err != nil {
		return nil, err
	}
	return response.Results, nil
}

// Get retrieves a v5 vehicle by its string identifier.
func (s *V5Service) Get(id string) (*V5Vehicle, error) {
	endpoint, err := v5VehiclePath(id)
	if err != nil {
		return nil, err
	}
	response := &V5Vehicle{}
	if err := s.vehicleRequest(http.MethodGet, endpoint, nil, response); err != nil {
		return nil, err
	}
	return response, nil
}

// Create creates a v5 vehicle using the supplied fields.
func (s *V5Service) Create(vehicle *V5Vehicle) (*V5Vehicle, error) {
	if vehicle == nil {
		return nil, errors.New("vehicles: vehicle is required")
	}
	response := &V5Vehicle{}
	if err := s.vehicleRequest(http.MethodPost, v5VehiclesEndpoint, vehicle, response); err != nil {
		return nil, err
	}
	return response, nil
}

// Update patches a v5 vehicle. Nil fields are omitted; non-nil pointers preserve
// explicit empty, false, and zero values.
func (s *V5Service) Update(id string, vehicle *V5Vehicle) (*V5Vehicle, error) {
	endpoint, err := v5VehiclePath(id)
	if err != nil {
		return nil, err
	}
	if vehicle == nil {
		return nil, errors.New("vehicles: vehicle is required")
	}
	response := &V5Vehicle{}
	if err := s.vehicleRequest(http.MethodPatch, endpoint, vehicle, response); err != nil {
		return nil, err
	}
	return response, nil
}

// Delete removes a v5 vehicle and returns the documented vehicle response.
func (s *V5Service) Delete(id string) (*V5Vehicle, error) {
	endpoint, err := v5VehiclePath(id)
	if err != nil {
		return nil, err
	}
	response := &V5Vehicle{}
	if err := s.vehicleRequest(http.MethodDelete, endpoint, &struct{}{}, response); err != nil {
		return nil, err
	}
	return response, nil
}
