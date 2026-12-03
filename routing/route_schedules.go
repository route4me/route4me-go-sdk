package routing

import (
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

const routeSchedulesEndpoint = "/api/v5.0/recurring-routes/route-schedules"

// RecurringRoutesBaseURL is the default base URL for recurring route schedules.
const RecurringRoutesBaseURL = "https://wh.route4me.com/modules"

// RecurringRoutesService manages recurring schedules and their route assignments.
type RecurringRoutesService struct {
	Client *route4me.Client
}

// NewRecurringRoutesService creates a service for the API v5 recurring routes host.
func NewRecurringRoutesService(apiKey string) *RecurringRoutesService {
	return NewRecurringRoutesServiceWithOptions(apiKey, route4me.DefaultTimeout, RecurringRoutesBaseURL)
}

// NewRecurringRoutesServiceWithOptions creates a service with a custom timeout and base URL.
func NewRecurringRoutesServiceWithOptions(apiKey string, timeout time.Duration, baseURL string) *RecurringRoutesService {
	return &RecurringRoutesService{Client: route4me.NewClientWithOptions(apiKey, timeout, baseURL)}
}

// RouteSchedule assigns a route to a recurring schedule and optionally to a member or vehicle.
type RouteSchedule struct {
	RouteID     string  `json:"route_id"`
	ScheduleUID string  `json:"schedule_uid"`
	MemberID    *int64  `json:"member_id,omitempty"`
	VehicleID   *string `json:"vehicle_id,omitempty"`
}

// RouteScheduleUpdate contains the fields to send when updating an assignment.
// A nil field is omitted. A non-nil pointer sends its value, including zero or an empty string.
type RouteScheduleUpdate struct {
	ScheduleUID *string `json:"schedule_uid,omitempty"`
	MemberID    *int64  `json:"member_id,omitempty"`
	VehicleID   *string `json:"vehicle_id,omitempty"`
}

func (s *RecurringRoutesService) routeSchedules(method, path string, input interface{}) ([]RouteSchedule, error) {
	var response struct {
		Data []RouteSchedule `json:"data"`
	}
	if err := s.Client.Do(method, path, input, &response); err != nil {
		return nil, err
	}
	return response.Data, nil
}

// ListRouteSchedules retrieves all route schedule assignments without pagination.
func (s *RecurringRoutesService) ListRouteSchedules() ([]RouteSchedule, error) {
	return s.routeSchedules(http.MethodGet, routeSchedulesEndpoint, nil)
}

// CreateRouteSchedule assigns a recurring schedule to a route and returns the resulting list.
func (s *RecurringRoutesService) CreateRouteSchedule(input *RouteSchedule) ([]RouteSchedule, error) {
	if input == nil || input.RouteID == "" || input.ScheduleUID == "" {
		return nil, errors.New("routing: a route ID and schedule UID are required")
	}
	return s.routeSchedules(http.MethodPost, routeSchedulesEndpoint, input)
}

// UpdateRouteSchedule updates assignments for the given route and returns the resulting list.
func (s *RecurringRoutesService) UpdateRouteSchedule(routeID string, changes *RouteScheduleUpdate) ([]RouteSchedule, error) {
	endpoint, err := routeIDPath(routeSchedulesEndpoint, routeID)
	if err != nil || changes == nil {
		return nil, errors.New("routing: a route ID and schedule changes are required")
	}
	return s.routeSchedules(http.MethodPut, endpoint, changes)
}

func routeIDPath(prefix, routeID string) (string, error) {
	if routeID == "" || routeID == "." || routeID == ".." {
		return "", errors.New("routing: a route ID is required")
	}
	return prefix + "/" + url.PathEscape(routeID), nil
}
