package routing

import (
	"net/http"
	"strconv"
)

const scheduleCalendarEndpoint = "/api/schedule_calendar_data.php"

// ScheduleCalendarQuery selects the dates and resource counts in a calendar.
// Dates use YYYY-MM-DD. Nil pointers omit optional parameters; non-nil pointers
// preserve explicit false flags and a zero timezone offset.
type ScheduleCalendarQuery struct {
	DateFromString        string
	DateToString          string
	MemberID              *int64
	TimezoneOffsetMinutes *int
	ShowOrders            *bool
	ShowContacts          *bool
	RoutesCount           *bool
}

// ScheduleCalendar contains resource counts keyed by YYYY-MM-DD date strings.
type ScheduleCalendar struct {
	AddressBook map[string]int `json:"address_book"`
	Orders      map[string]int `json:"orders"`
	RoutesCount map[string]int `json:"routes_count"`
}

type scheduleCalendarRequest struct {
	DateFromString        string `http:"date_from_string"`
	DateToString          string `http:"date_to_string"`
	MemberID              *int64 `http:"member_id"`
	TimezoneOffsetMinutes *int   `http:"timezone_offset_minutes"`
	Orders                string `http:"orders"`
	AddressBook           string `http:"ab"`
	RoutesCount           string `http:"routes_count"`
}

func calendarFlag(value *bool) string {
	if value == nil {
		return ""
	}
	return strconv.FormatBool(*value)
}

// GetScheduleCalendar retrieves scheduled contact, order, and route counts.
// A nil query leaves the selection to the API defaults. Timezone offsets are
// sent unchanged in minutes, and boolean flags use the API's true/false format.
func (s *Service) GetScheduleCalendar(query *ScheduleCalendarQuery) (*ScheduleCalendar, error) {
	if query == nil {
		query = &ScheduleCalendarQuery{}
	}
	request := &scheduleCalendarRequest{
		DateFromString: query.DateFromString, DateToString: query.DateToString,
		MemberID: query.MemberID, TimezoneOffsetMinutes: query.TimezoneOffsetMinutes,
		Orders: calendarFlag(query.ShowOrders), AddressBook: calendarFlag(query.ShowContacts),
		RoutesCount: calendarFlag(query.RoutesCount),
	}
	response := &ScheduleCalendar{}
	return response, s.Client.Do(http.MethodGet, scheduleCalendarEndpoint, request, response)
}
