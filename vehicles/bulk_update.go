package vehicles

import (
	"bytes"
	"encoding/json"
	"errors"
)

// BulkVehicleUpdate contains the writable fields in the v5 bulk-update schema.
// ID is required. Nil pointers omit fields; non-nil pointers send explicit empty
// strings or zero values. These fields do not encode JSON null values.
type BulkVehicleUpdate struct {
	ID           string  `json:"vehicle_id"`
	Alias        *string `json:"vehicle_alias,omitempty"`
	VIN          *string `json:"vehicle_vin,omitempty"`
	RegStateID   *int64  `json:"vehicle_reg_state_id,omitempty"`
	RegCountryID *int64  `json:"vehicle_reg_country_id,omitempty"`
	LicensePlate *string `json:"vehicle_license_plate,omitempty"`
	// TypeID accepts a JSON integer token (schema) or string (.NET/Node),
	// preserving the supplied representation. Nil omits it; null is invalid.
	TypeID       json.RawMessage `json:"vehicle_type_id,omitempty"`
	Make         *string         `json:"vehicle_make,omitempty"`
	ModelYear    *int            `json:"vehicle_model_year,omitempty"`
	Model        *string         `json:"vehicle_model,omitempty"`
	YearAcquired *int            `json:"vehicle_year_acquired,omitempty"`
	FuelType     *string         `json:"fuel_type,omitempty"`
	ProfileID    *string         `json:"vehicle_profile_id,omitempty"`
}

// BulkUpdate submits vehicle changes as one JSON request and returns the HTTP
// 202 acknowledgment without polling or interpreting it as completion. Record
// order is preserved. Client validation requires at least one update, an ID on
// every record, and a string or integer token for each supplied TypeID.
func (s *V5Service) BulkUpdate(updates []BulkVehicleUpdate) (*BulkResponse, error) {
	if len(updates) == 0 {
		return nil, errors.New("vehicles: at least one vehicle update is required")
	}
	for i := range updates {
		update := &updates[i]
		if update.ID == "" {
			return nil, errors.New("vehicles: each bulk update requires a vehicle ID")
		}
		if len(update.TypeID) > 0 && !validBulkVehicleType(update.TypeID) {
			return nil, errors.New("vehicles: vehicle_type_id must be a JSON string or integer token")
		}
	}
	input := struct {
		Vehicles []BulkVehicleUpdate `json:"vehicles"`
	}{Vehicles: updates}
	return s.bulkRequest(v5VehiclesEndpoint+"/bulk/update", &input)
}

func validBulkVehicleType(raw json.RawMessage) bool {
	if !json.Valid(raw) {
		return false
	}
	token := bytes.TrimSpace(raw)
	if token[0] == '"' {
		return true
	}
	// Valid JSON numbers start with a digit or minus. Fractions and exponents
	// are the only numeric forms excluded by the integer-token contract.
	first := token[0]
	if first != '-' && (first < '0' || first > '9') {
		return false
	}
	return bytes.IndexAny(token, ".eE") == -1
}
