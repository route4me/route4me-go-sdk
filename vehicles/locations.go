package vehicles

import (
	"net/http"
	"net/url"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

// V5BaseURL is the base URL for the vehicle API v5 service.
const V5BaseURL = "https://wh.route4me.com/modules"

// V5Service manages vehicles and reads their locations from the API v5 host.
type V5Service struct {
	Client *route4me.Client
}

// NewV5Service creates a vehicle service using the API v5 host and default timeout.
func NewV5Service(apiKey string) *V5Service {
	return NewV5ServiceWithOptions(apiKey, route4me.DefaultTimeout, V5BaseURL)
}

// NewV5ServiceWithOptions creates a service with a custom timeout and base URL.
func NewV5ServiceWithOptions(apiKey string, timeout time.Duration, baseURL string) *V5Service {
	return &V5Service{Client: route4me.NewClientWithOptions(apiKey, timeout, baseURL)}
}

// Location contains the latest coordinates and activity timestamp for a vehicle.
type Location struct {
	VehicleID         string  `json:"vehicle_id"`
	ActivityTimestamp int64   `json:"activity_timestamp"`
	Latitude          float64 `json:"lat"`
	Longitude         float64 `json:"lng"`
}

// GetLocations returns the latest known locations, optionally filtered by vehicle IDs.
func (s *V5Service) GetLocations(ids ...string) ([]Location, error) {
	endpoint := "/api/v5.0/vehicles/location"
	if len(ids) > 0 {
		query := url.Values{"ids[]": ids}
		endpoint += "?" + query.Encode()
	}
	var response struct {
		Data []Location `json:"data"`
	}
	if err := s.Client.Do(http.MethodGet, endpoint, nil, &response); err != nil {
		return nil, err
	}
	return response.Data, nil
}
