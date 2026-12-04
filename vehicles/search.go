package vehicles

import (
	"errors"
	"net/http"
)

// V5VehicleSearchQuery is the JSON body for searching vehicle IDs by location.
// All three fields are sent, including zero coordinates. Nil VehicleIDs is sent
// as an empty array; the API defines the meaning of an empty selection.
type V5VehicleSearchQuery struct {
	VehicleIDs []string `json:"vehicle_ids"`
	Latitude   float64  `json:"lat"`
	Longitude  float64  `json:"lng"`
}

// Search retrieves vehicles using POST /api/v5.0/vehicles/search. It makes one
// request and retains the returned order without sorting or computing distance.
// This is separate from List's search_query filter and GetLocations.
func (s *V5Service) Search(query *V5VehicleSearchQuery) ([]V5Vehicle, error) {
	if query == nil {
		return nil, errors.New("vehicles: a search query is required")
	}
	input := *query
	if input.VehicleIDs == nil {
		input.VehicleIDs = []string{}
	}
	var result []V5Vehicle
	if err := s.vehicleRequest(http.MethodPost, v5VehiclesEndpoint+"/search", &input, &result); err != nil {
		return nil, err
	}
	return result, nil
}
