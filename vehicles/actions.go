package vehicles

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

// TemporaryAssignmentParams supplies the POST /vehicles/assign body. The schema
// and Node client use integer member IDs and expiry timestamps; the .NET and
// cURL examples use quoted integers. Supply either JSON representation in the
// two required raw fields. Values retain their exact spelling and precision.
// ExpiresAt is a Unix timestamp. Nil optional pointers omit fields; non-nil
// pointers retain explicit empty strings and false. The API validates selectors.
type TemporaryAssignmentParams struct {
	VehicleID        *string         `json:"vehicle_id,omitempty"`
	LicensePlate     *string         `json:"vehicle_license_plate,omitempty"`
	AssignedMemberID json.RawMessage `json:"assigned_member_id"`
	ExpiresAt        json.RawMessage `json:"expires_at"`
	ForceAssignment  *bool           `json:"force-assignment,omitempty"`
}

// TemporaryAssignment is one assignment in the documented response array.
// Member IDs accept quoted or numeric JSON without floating-point conversion.
type TemporaryAssignment struct {
	VehicleID        string      `json:"vehicle_id"`
	ExpiresAt        *string     `json:"expires_at"`
	OriginalMemberID json.Number `json:"original_member_id"`
	AssignedMemberID json.Number `json:"assigned_member_id"`
}

// AssignTemporary assigns a vehicle to a member until the supplied expiry.
// The .NET CreateTemporaryVehicle method resolves to this same /vehicles/assign
// endpoint. It does not call a /vehicles/temporary endpoint or create a route.
// HTTP 200 returns the response array in order, including empty/null semantics.
func (s *V5Service) AssignTemporary(params *TemporaryAssignmentParams) ([]TemporaryAssignment, error) {
	if params == nil || !assignmentInteger(params.AssignedMemberID) || !assignmentInteger(params.ExpiresAt) {
		return nil, errors.New("vehicles: assignment member ID and expiry must be JSON integers or quoted integers")
	}
	var result []TemporaryAssignment
	if err := s.vehicleAction("/assign", params, &result); err != nil {
		return nil, err
	}
	return result, nil
}

func assignmentInteger(raw json.RawMessage) bool {
	if !json.Valid(raw) {
		return false
	}
	value := strings.TrimSpace(string(raw))
	if value[0] == '"' {
		if json.Unmarshal(raw, &value) != nil {
			return false
		}
	}
	value = strings.TrimPrefix(value, "-")
	if value == "" {
		return false
	}
	for _, digit := range value {
		if digit < '0' || digit > '9' {
			return false
		}
	}
	return true
}

// VehicleOrderParams supplies the required vehicle and position fields for
// POST /vehicles/execute. Zero coordinates are sent explicitly.
type VehicleOrderParams struct {
	VehicleID string  `json:"vehicle_id"`
	Latitude  float64 `json:"lat"`
	Longitude float64 `json:"lng"`
}

// VehicleOrder is the documented execution response, with an exact order ID.
type VehicleOrder struct {
	VehicleID string      `json:"vehicle_id"`
	OrderID   json.Number `json:"order_id"`
}

// ExecuteOrder submits one vehicle order at the supplied position and decodes
// its HTTP 200 response. The .NET ExecuteVehicleOrder and Node execute methods
// both use /vehicles/execute, not /vehicles/execute-order. No polling, payment
// or additional provisioning request is performed by this method.
func (s *V5Service) ExecuteOrder(params *VehicleOrderParams) (*VehicleOrder, error) {
	if params == nil || params.VehicleID == "" {
		return nil, errors.New("vehicles: vehicle order parameters with a vehicle ID are required")
	}
	var result VehicleOrder
	if err := s.vehicleAction("/execute", params, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

type vehicleActionError struct{ cause error }

func (err *vehicleActionError) Error() string { return "vehicles: vehicle action request failed" }
func (err *vehicleActionError) Unwrap() error { return err.cause }

// Keep the configured client and existing response/error handling, but refuse
// redirects for these writes without changing other V5Service operations.
func (s *V5Service) vehicleAction(endpoint string, input, output interface{}) error {
	client := *s.Client
	httpClient := *client.Client
	httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	client.Client = &httpClient
	service := *s
	service.Client = &client
	if err := service.vehicleRequest(http.MethodPost, v5VehiclesEndpoint+endpoint, input, output); err != nil {
		return &vehicleActionError{cause: err}
	}
	return nil
}
