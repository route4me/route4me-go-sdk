package vehicles

import (
	"encoding/json"
	"net/http"
)

// VehicleTrackQuery optionally filters a vehicle's track by start and end date,
// for example "2026-01-01". Nil fields omit filters; non-nil fields are forwarded
// unchanged, including explicit empty strings.
type VehicleTrackQuery struct {
	Start *string `http:"start"`
	End   *string `http:"end"`
}

// VehicleTrackPoint is a position in a vehicle's recorded track. Numeric IDs,
// timestamps and coordinates retain their exact text, accepting both numeric
// and quoted numeric representations. Nil altitude/speed fields represent
// omitted or null values; non-nil fields retain explicit zero.
type VehicleTrackPoint struct {
	RouteID   string      `json:"route_id"`
	VehicleID string      `json:"vehicle_id"`
	MemberID  json.Number `json:"member_id"`
	Latitude  json.Number `json:"lat"`
	Longitude json.Number `json:"lng"`
	Altitude  *float64    `json:"altitude"`
	Speed     *float64    `json:"speed"`
	Timestamp json.Number `json:"timestamp"`
}

// GetTrack retrieves one vehicle's recorded track, optionally filtered by date.
// The vehicle ID is escaped as one path segment. This is separate from the
// latest-known positions returned by GetLocations.
func (s *V5Service) GetTrack(id string, query *VehicleTrackQuery) ([]VehicleTrackPoint, error) {
	endpoint, err := v5VehiclePath(id)
	if err != nil {
		return nil, err
	}
	var input interface{}
	if query != nil {
		input = query
	}
	var response struct {
		Data []VehicleTrackPoint `json:"data"`
	}
	if err := s.vehicleRequest(http.MethodGet, endpoint+"/track", input, &response); err != nil {
		return nil, err
	}
	return response.Data, nil
}
