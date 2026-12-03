package routing_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/routing"
)

func calendarExampleServer(query url.Values, response string) *httptest.Server {
	query.Set("api_key", "example-key")
	query.Set("format", "json")
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/schedule_calendar_data.php" || !reflect.DeepEqual(r.URL.Query(), query) {
			http.Error(w, "unexpected calendar request", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, response)
	}))
}

func ExampleService_GetScheduleCalendar() {
	// A synthetic server keeps the example independent of provider credentials.
	server := calendarExampleServer(url.Values{
		"date_from_string": {"2026-01-01"}, "date_to_string": {"2026-01-31"},
		"timezone_offset_minutes": {"0"}, "orders": {"true"}, "ab": {"true"}, "routes_count": {"true"},
	}, `{"address_book":{"2026-01-01":2},"orders":{"2026-01-01":4},"routes_count":{"2026-01-01":3}}`)
	defer server.Close()
	service := &routing.Service{Client: route4me.NewClientWithOptions("example-key", time.Second, server.URL)}
	show, offset := true, 0
	calendar, err := service.GetScheduleCalendar(&routing.ScheduleCalendarQuery{
		DateFromString: "2026-01-01", DateToString: "2026-01-31", TimezoneOffsetMinutes: &offset,
		ShowOrders: &show, ShowContacts: &show, RoutesCount: &show,
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Printf("2026-01-01: %d contacts, %d orders, %d routes\n",
		calendar.AddressBook["2026-01-01"], calendar.Orders["2026-01-01"], calendar.RoutesCount["2026-01-01"])
	// Output: 2026-01-01: 2 contacts, 4 orders, 3 routes
}

func ExampleService_GetScheduleCalendar_routesCount() {
	server := calendarExampleServer(url.Values{"routes_count": {"true"}}, `{"routes_count":{"2026-01-01":3}}`)
	defer server.Close()
	service := &routing.Service{Client: route4me.NewClientWithOptions("example-key", time.Second, server.URL)}
	show := true
	calendar, err := service.GetScheduleCalendar(&routing.ScheduleCalendarQuery{RoutesCount: &show})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Printf("2026-01-01: %d routes\n", calendar.RoutesCount["2026-01-01"])
	// Output: 2026-01-01: 3 routes
}
