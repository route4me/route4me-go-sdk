package routing

import (
	"encoding/json"
	"errors"
	"net/http"
)

// RouteScheduleDetail includes the route assignment and its schedule definition.
type RouteScheduleDetail struct {
	RouteSchedule
	RouteName string             `json:"route_name,omitempty"`
	Schedule  *RecurringSchedule `json:"schedule,omitempty"`
}

// A present data field, even when null, distinguishes the list envelope from
// a bare assignment. Decode the records directly without copying the JSON.
type routeScheduleRows struct {
	present bool
	rows    []RouteScheduleDetail
}

func (r *routeScheduleRows) UnmarshalJSON(data []byte) error {
	r.present = true
	return json.Unmarshal(data, &r.rows)
}

// GetRouteSchedule returns assignments for one route. A bare assignment from
// the schema is returned as one entry; the list from the service retains its order.
func (s *RecurringRoutesService) GetRouteSchedule(routeID string) ([]RouteScheduleDetail, error) {
	endpoint, err := routeIDPath(routeSchedulesEndpoint, routeID)
	if err != nil {
		return nil, err
	}
	return s.routeScheduleDetails(http.MethodGet, endpoint, nil)
}

// RouteScheduleReplacement holds the assignment and its replacement definition.
// Nil fields are omitted. A pointer to an empty blacklist sends an empty array.
type RouteScheduleReplacement struct {
	RouteScheduleUpdate
	Name                        *string         `json:"name,omitempty"`
	ScheduleBlacklist           *[]string       `json:"schedule_blacklist,omitempty"`
	AdvanceInterval             *int            `json:"advance_interval,omitempty"`
	AdvanceScheduleIntervalDays *int            `json:"advance_schedule_interval_days,omitempty"`
	Rule                        json.RawMessage `json:"schedule,omitempty"`
	Timezone                    *string         `json:"timezone,omitempty"`
}

// ReplaceRouteSchedule replaces an assignment's schedule configuration for one route.
func (s *RecurringRoutesService) ReplaceRouteSchedule(routeID string, replacement *RouteScheduleReplacement) ([]RouteScheduleDetail, error) {
	endpoint, err := routeIDPath(routeSchedulesEndpoint+"/replace", routeID)
	if err != nil {
		return nil, err
	}
	if replacement == nil {
		return nil, errors.New("routing: a replacement schedule is required")
	}
	return s.routeScheduleDetails(http.MethodPut, endpoint, replacement)
}

func (s *RecurringRoutesService) routeScheduleDetails(method, endpoint string, input interface{}) ([]RouteScheduleDetail, error) {
	var response *struct {
		RouteScheduleDetail
		Data routeScheduleRows `json:"data"`
	}
	if err := s.Client.Do(method, endpoint, input, &response); err != nil || response == nil {
		return nil, err
	}
	if response.Data.present {
		return response.Data.rows, nil
	}
	return []RouteScheduleDetail{response.RouteScheduleDetail}, nil
}

// RouteSchedulePreview shows the schedule state for dates within a range.
type RouteSchedulePreview struct {
	Version string                     `json:"version"`
	Dates   []RouteSchedulePreviewDate `json:"dates"`
}

// RouteSchedulePreviewDate describes a single date in a preview.
type RouteSchedulePreviewDate struct {
	Date      string `json:"date"`
	Scheduled bool   `json:"scheduled"`
	Created   bool   `json:"created"`
	Excluded  bool   `json:"excluded"`
}

// GetRouteSchedulePreview looks up the route's preview between start and end.
// Supply dates as YYYY-MM-DD. An empty boundary is omitted.
func (s *RecurringRoutesService) GetRouteSchedulePreview(routeID, start, end string) (*RouteSchedulePreview, error) {
	endpoint, err := routeIDPath(routeSchedulesEndpoint, routeID)
	if err != nil {
		return nil, err
	}
	query := &struct {
		Start string `http:"start"`
		End   string `http:"end"`
	}{Start: start, End: end}
	var preview *RouteSchedulePreview
	if err := s.Client.Do(http.MethodGet, endpoint+"/preview", query, &preview); err != nil {
		return nil, err
	}
	return preview, nil
}
