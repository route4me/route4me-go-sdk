package routing

import (
	"encoding/json"
	"errors"
	"net/http"
)

// MasterRouteRequest identifies a route and the schedule to use for its copies.
// Set Sync to request synchronous or asynchronous handling explicitly.
type MasterRouteRequest struct {
	RouteScheduleReplacement
	RouteID   string  `json:"route_id"`
	RouteName *string `json:"route_name,omitempty"`
	Sync      *bool   `json:"sync,omitempty"`
}

// MasterRouteResult contains the acknowledgement and any returned assignment.
type MasterRouteResult struct {
	Status bool                 `json:"status"`
	Data   *RouteScheduleDetail `json:"data,omitempty"`
}

type masterRouteReply struct {
	Status *bool                `json:"status"`
	Data   *RouteScheduleDetail `json:"data"`
}

func (r *masterRouteReply) UnmarshalJSON(data []byte) error {
	if len(data) > 0 && data[0] == '{' {
		type object masterRouteReply
		return json.Unmarshal(data, (*object)(r))
	}
	return json.Unmarshal(data, &r.Status)
}

// CreateMasterRoute configures a route as a recurring master route. It returns
// the acknowledgement from this request without following up on asynchronous work.
func (s *RecurringRoutesService) CreateMasterRoute(input *MasterRouteRequest) (*MasterRouteResult, error) {
	if input == nil || input.RouteID == "" {
		return nil, errors.New("routing: a master route ID is required")
	}
	var reply masterRouteReply
	if err := s.Client.Do(http.MethodPost, "/api/v5.0/recurring-routes/master-routes", input, &reply); err != nil {
		return nil, err
	}
	if reply.Status == nil {
		return nil, errors.New("routing: missing master route status")
	}
	return &MasterRouteResult{Status: *reply.Status, Data: reply.Data}, nil
}
