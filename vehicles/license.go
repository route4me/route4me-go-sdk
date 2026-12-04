package vehicles

import (
	"errors"
	"net/http"
)

// VehicleLicense is the vehicle and profile returned by a license-plate lookup.
// The embedded vehicle retains the same optional fields as other v5 responses.
type VehicleLicense struct {
	V5Vehicle
	Profile *VehicleLicenseProfile `json:"profile,omitempty"`
}

// VehicleLicenseProfile describes the profile included in a license-plate lookup.
type VehicleLicenseProfile struct {
	Name                   *string  `json:"name,omitempty"`
	Height                 *float64 `json:"height,omitempty"`
	Width                  *float64 `json:"width,omitempty"`
	Length                 *float64 `json:"length,omitempty"`
	Weight                 *float64 `json:"weight,omitempty"`
	MaxWeightPerAxle        *float64 `json:"max_weight_per_axle,omitempty"`
	FuelType               *string  `json:"fuel_type,omitempty"`
	FuelConsumptionCity    *float64 `json:"fuel_consumption_city,omitempty"`
	FuelConsumptionHighway *float64 `json:"fuel_consumption_highway,omitempty"`
	HazmatType             *string  `json:"hazmat_type,omitempty"`
	Code                   *string  `json:"vehicle_profile_code,omitempty"`
}

// GetProfileByLicense retrieves a v5 vehicle and its profile by license plate.
// The plate must be nonempty and is forwarded unchanged as a query value.
// This uses the v5 license endpoint, separate from legacy vehicle lookup.
func (s *V5Service) GetProfileByLicense(plate string) (*VehicleLicense, error) {
	if plate == "" {
		return nil, errors.New("vehicles: a license plate is required")
	}
	input := &struct {
		Plate string `http:"vehicle_license_plate"`
	}{Plate: plate}
	var response *VehicleLicense
	if err := s.vehicleRequest(http.MethodGet, v5VehiclesEndpoint+"/license", input, &response); err != nil {
		return nil, err
	}
	return response, nil
}
