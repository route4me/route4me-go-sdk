package routing

import "net/http"

const scheduledRoutesEndpoint = "/api/v5.0/recurring-routes/scheduled-routes"

// ScheduledRouteCopiesQuery selects copies of a route. RouteDate uses YYYY-MM-DD.
type ScheduledRouteCopiesQuery struct {
	RouteID    string `json:"route_id,omitempty"`
	ScheduleID string `json:"schedule_id,omitempty"`
	RouteDate  string `json:"route_date,omitempty"`
}

// ScheduledRouteCopies lists child routes generated from a parent route.
type ScheduledRouteCopies struct {
	ParentRouteID   string               `json:"parent_route_id"`
	ScheduledRoutes []ScheduledRouteCopy `json:"scheduled_routes"`
}

// ScheduledRouteCopy describes one generated route.
type ScheduledRouteCopy struct {
	ScheduleUID  string `json:"schedule_uid"`
	ChildRouteID string `json:"child_route_id"`
	RouteDate    string `json:"route_date"`
}

// IsScheduledRouteCopy reports the copy status of the supplied route.
func (s *RecurringRoutesService) IsScheduledRouteCopy(routeID string) (bool, error) {
	endpoint, err := routeIDPath(scheduledRoutesEndpoint+"/is-copy", routeID)
	if err != nil {
		return false, err
	}
	status := routeScheduleStatus{missing: "routing: missing scheduled route copy status"}
	err = s.Client.Do(http.MethodGet, endpoint, nil, &status)
	return status.value, err
}

// GetScheduledRouteCopies retrieves the copies matching the supplied fields.
func (s *RecurringRoutesService) GetScheduledRouteCopies(query ScheduledRouteCopiesQuery) (*ScheduledRouteCopies, error) {
	var copies *ScheduledRouteCopies
	if err := s.Client.Do(http.MethodPost, scheduledRoutesEndpoint+"/get-copies", &query, &copies); err != nil {
		return nil, err
	}
	return copies, nil
}
