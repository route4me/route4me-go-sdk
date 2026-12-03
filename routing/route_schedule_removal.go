package routing

import (
	"encoding/json"
	"errors"
	"net/http"
)

type routeScheduleDeletion bool

// The schema uses a boolean, while clients also receive a status object.
func (status *routeScheduleDeletion) UnmarshalJSON(data []byte) error {
	var value *bool
	if len(data) > 0 && data[0] == '{' {
		var object struct {
			Status *bool `json:"status"`
		}
		if err := json.Unmarshal(data, &object); err != nil {
			return err
		}
		value = object.Status
	} else if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	if value == nil {
		return errors.New("routing: missing route schedule deletion status")
	}
	*status = routeScheduleDeletion(*value)
	return nil
}

// DeleteRouteSchedules removes all schedule assignments for one route.
func (s *RecurringRoutesService) DeleteRouteSchedules(routeID string) (bool, error) {
	endpoint, err := routeSchedulePath(routeID)
	if err != nil {
		return false, err
	}
	var status routeScheduleDeletion
	err = s.Client.Do(http.MethodDelete, endpoint, nil, &status)
	return bool(status), err
}

// RouteScheduleItemsResult holds the list or status returned by item removal.
type RouteScheduleItemsResult struct {
	Data   []RouteSchedule `json:"data"`
	Status *bool           `json:"status,omitempty"`
}

// DeleteRouteScheduleItems removes schedule items for one route.
func (s *RecurringRoutesService) DeleteRouteScheduleItems(routeID string) (*RouteScheduleItemsResult, error) {
	endpoint, err := routeSchedulePath(routeID)
	if err != nil {
		return nil, err
	}
	var result RouteScheduleItemsResult
	if err := s.Client.Do(http.MethodDelete, endpoint+"/items", nil, &result); err != nil {
		return nil, err
	}
	return &result, nil
}
