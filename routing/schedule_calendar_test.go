package routing_test

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/routing"
)

type calendarTransport func(*http.Request) (*http.Response, error)

func (transport calendarTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

func calendarResponse(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}
}

func TestScheduleCalendarRequest(t *testing.T) {
	show, hide, zero, offset, member := true, false, 0, -240, int64(42)
	cases := []struct {
		name  string
		query *routing.ScheduleCalendarQuery
		want  url.Values
	}{
		{
			name: "all resource counts",
			query: &routing.ScheduleCalendarQuery{
				DateFromString: "2026-01-01", DateToString: "2026-01-31",
				MemberID: &member, TimezoneOffsetMinutes: &offset,
				ShowOrders: &show, ShowContacts: &show, RoutesCount: &show,
			},
			want: url.Values{
				"date_from_string": {"2026-01-01"}, "date_to_string": {"2026-01-31"},
				"member_id": {"42"}, "timezone_offset_minutes": {"-240"},
				"orders": {"true"}, "ab": {"true"}, "routes_count": {"true"},
			},
		},
		{
			name: "explicit false and zero",
			query: &routing.ScheduleCalendarQuery{
				TimezoneOffsetMinutes: &zero, ShowOrders: &hide, ShowContacts: &hide, RoutesCount: &hide,
			},
			want: url.Values{"timezone_offset_minutes": {"0"}, "orders": {"false"}, "ab": {"false"}, "routes_count": {"false"}},
		},
		{name: "route counts only", query: &routing.ScheduleCalendarQuery{RoutesCount: &show}, want: url.Values{"routes_count": {"true"}}},
		{name: "API defaults", want: url.Values{}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			client := route4me.NewClientWithOptions("example-key", route4me.DefaultTimeout, "https://example.invalid")
			calls := 0
			client.Client.Transport = calendarTransport(func(request *http.Request) (*http.Response, error) {
				calls++
				if request.Method != http.MethodGet || request.URL.Host != "example.invalid" || request.URL.Path != "/api/schedule_calendar_data.php" {
					t.Fatalf("unexpected request: %s %s", request.Method, request.URL.Path)
				}
				test.want.Set("api_key", "example-key")
				test.want.Set("format", "json")
				if got := request.URL.Query(); !reflect.DeepEqual(got, test.want) {
					t.Errorf("query = %v, want %v", got, test.want)
				}
				if request.Body != nil {
					body, err := io.ReadAll(request.Body)
					if err != nil || len(body) != 0 {
						t.Errorf("GET body = %q, error = %v", body, err)
					}
				}
				return calendarResponse(http.StatusOK, `{"address_book":{"2026-01-01":2},"orders":{"2026-01-01":0},"routes_count":{"2026-01-01":3,"2026-01-02":1}}`), nil
			})
			service := &routing.Service{Client: client}
			response, err := service.GetScheduleCalendar(test.query)
			if err != nil {
				t.Fatal(err)
			}
			if response.AddressBook["2026-01-01"] != 2 || response.RoutesCount["2026-01-01"] != 3 || response.RoutesCount["2026-01-02"] != 1 {
				t.Errorf("response = %#v", response)
			}
			if count, ok := response.Orders["2026-01-01"]; !ok || count != 0 {
				t.Errorf("zero order count not preserved: %v", response.Orders)
			}
			if calls != 1 {
				t.Errorf("requests = %d, want 1", calls)
			}
		})
	}
}

func TestScheduleCalendarErrors(t *testing.T) {
	transportError := errors.New("synthetic transport failure")
	cases := []struct {
		name      string
		status    int
		body      string
		transport error
		want      error
		message   string
	}{
		{name: "transport", transport: transportError, want: transportError},
		{name: "HTTP status", status: http.StatusBadGateway, body: "gateway failed", want: route4me.InvalidStatusCode},
		{name: "API error", status: http.StatusBadRequest, body: `{"errors":["invalid date range"]}`, message: "invalid date range"},
		{name: "malformed response", status: http.StatusOK, body: "{"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			client := route4me.NewClientWithOptions("example-key", route4me.DefaultTimeout, "https://example.invalid")
			client.Client.Transport = calendarTransport(func(*http.Request) (*http.Response, error) {
				if test.transport != nil {
					return nil, test.transport
				}
				return calendarResponse(test.status, test.body), nil
			})
			_, err := (&routing.Service{Client: client}).GetScheduleCalendar(nil)
			if err == nil {
				t.Fatal("expected error")
			}
			if test.want != nil && !errors.Is(err, test.want) {
				t.Errorf("error = %v, want %v", err, test.want)
			}
			if test.message != "" && err.Error() != test.message {
				t.Errorf("error = %v, want %q", err, test.message)
			}
		})
	}
}
