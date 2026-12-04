package vehicles

import (
	"errors"
	"net/http"
)

// PendingVehicle describes a pending telematics vehicle to synchronize.
// The gateway IDs and alias are sent on every request. Optional pointers
// preserve explicit empty and zero values.
type PendingVehicle struct {
	Alias                       string  `json:"vehicle_alias"`
	GatewayConnectionID         int64   `json:"r4m_telematics_gateway_connection_id"`
	GatewayVehicleID            int64   `json:"r4m_telematics_gateway_vehicle_id"`
	VIN                         *string `json:"vehicle_vin,omitempty"`
	RegStateID                  *int64  `json:"vehicle_reg_state_id,omitempty"`
	RegCountryID                *int64  `json:"vehicle_reg_country_id,omitempty"`
	LicensePlate                *string `json:"vehicle_license_plate,omitempty"`
	TypeID                      *string `json:"vehicle_type_id,omitempty"`
	Make                        *string `json:"vehicle_make,omitempty"`
	ModelYear                   *int    `json:"vehicle_model_year,omitempty"`
	Model                       *string `json:"vehicle_model,omitempty"`
	YearAcquired                *int    `json:"vehicle_year_acquired,omitempty"`
	FuelType                    *string `json:"fuel_type,omitempty"`
	ExternalTelematicsVehicleID *int64  `json:"external_telematics_vehicle_id,omitempty"`
}

// SyncPending synchronizes a pending gateway vehicle and returns its v5 vehicle record.
func (s *V5Service) SyncPending(input *PendingVehicle) (*V5Vehicle, error) {
	if input == nil || input.Alias == "" {
		return nil, errors.New("vehicles: a pending vehicle with an alias is required")
	}
	response := &V5Vehicle{}
	if err := s.vehicleRequest(http.MethodPost, v5VehiclesEndpoint+"/sync/pending", input, response); err != nil {
		return nil, err
	}
	return response, nil
}
