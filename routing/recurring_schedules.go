package routing

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
)

const recurringSchedulesEndpoint = "/api/v5.0/recurring-routes/schedules"

// RecurringSchedule describes a schedule definition. Nil fields are omitted on
// writes. Use a pointer to an empty blacklist to clear it. Rule preserves the
// recurrence JSON as supplied, including a JSON string or an array of rules.
type RecurringSchedule struct {
	ScheduleUID                 string          `json:"schedule_uid,omitempty"`
	Name                        *string         `json:"name,omitempty"`
	RootMemberID                *int64          `json:"root_member_id,omitempty"`
	AdvanceInterval             *int            `json:"advance_interval,omitempty"`
	AdvanceScheduleIntervalDays *int            `json:"advance_schedule_interval_days,omitempty"`
	ScheduleBlacklist           *[]string       `json:"schedule_blacklist,omitempty"`
	Timezone                    *string         `json:"timezone,omitempty"`
	Rule                        json.RawMessage `json:"schedule,omitempty"`
}

func (s *RecurringRoutesService) schedules(method, endpoint string, input interface{}) ([]RecurringSchedule, error) {
	var response struct {
		Data []RecurringSchedule `json:"data"`
	}
	if err := s.Client.Do(method, endpoint, input, &response); err != nil {
		return nil, err
	}
	return response.Data, nil
}

func scheduleDefinitionPath(uid string) (string, error) {
	if uid == "" || uid == "." || uid == ".." {
		return "", errors.New("routing: a schedule UID is required")
	}
	return recurringSchedulesEndpoint + "/" + url.PathEscape(uid), nil
}

// ListSchedules retrieves schedule definitions without pagination.
func (s *RecurringRoutesService) ListSchedules() ([]RecurringSchedule, error) {
	return s.schedules(http.MethodGet, recurringSchedulesEndpoint, nil)
}

// GetSchedule retrieves the schedule list returned for one UID.
func (s *RecurringRoutesService) GetSchedule(uid string) ([]RecurringSchedule, error) {
	endpoint, err := scheduleDefinitionPath(uid)
	if err != nil {
		return nil, err
	}
	return s.schedules(http.MethodGet, endpoint, nil)
}

// CreateSchedule creates a recurring schedule and returns the API's schedule list.
func (s *RecurringRoutesService) CreateSchedule(schedule *RecurringSchedule) ([]RecurringSchedule, error) {
	if schedule == nil {
		return nil, errors.New("routing: a schedule definition is required")
	}
	return s.schedules(http.MethodPost, recurringSchedulesEndpoint, schedule)
}

// UpdateSchedule sends the supplied definition fields to the UID in the path.
// ScheduleUID in the supplied definition is ignored.
func (s *RecurringRoutesService) UpdateSchedule(uid string, schedule *RecurringSchedule) ([]RecurringSchedule, error) {
	endpoint, err := scheduleDefinitionPath(uid)
	if err != nil {
		return nil, err
	}
	if schedule == nil {
		return nil, errors.New("routing: a schedule definition is required")
	}
	changes := *schedule
	changes.ScheduleUID = ""
	return s.schedules(http.MethodPut, endpoint, &changes)
}

// DeleteSchedule deletes a schedule definition. Pass true to also delete its
// associated routes; false keeps the routes. The API returns the schedule list.
func (s *RecurringRoutesService) DeleteSchedule(uid string, withRoutes bool) ([]RecurringSchedule, error) {
	endpoint, err := scheduleDefinitionPath(uid)
	if err != nil {
		return nil, err
	}
	return s.schedules(http.MethodDelete, endpoint+"?with_routes="+strconv.FormatBool(withRoutes), nil)
}
