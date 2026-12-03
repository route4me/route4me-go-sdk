package routing_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/routing"
)

const schedulesPath = "/modules/api/v5.0/recurring-routes/route-schedules"
const scheduleListJSON = `{"data":[{"route_id":"route-1","schedule_uid":"daily","member_id":42,"vehicle_id":"van-1"},{"route_id":"route-2","schedule_uid":"weekly"}]}`

func TestRecurringRoutesRequests(t *testing.T) {
	if service := routing.NewRecurringRoutesService("sample"); service.Client.BaseURL != "https://wh.route4me.com/modules" || service.Client.Client.Timeout != route4me.DefaultTimeout {
		t.Fatal("unexpected default base URL or timeout")
	}
	zero, empty := int64(0), ""
	for _, tc := range []struct {
		method, path, body string
		call               func(*routing.RecurringRoutesService) ([]routing.RouteSchedule, error)
	}{
		{http.MethodGet, schedulesPath, "", (*routing.RecurringRoutesService).ListRouteSchedules},
		{http.MethodPost, schedulesPath, `{"route_id":"route-1","schedule_uid":"daily"}`, func(s *routing.RecurringRoutesService) ([]routing.RouteSchedule, error) {
			return s.CreateRouteSchedule(&routing.RouteSchedule{RouteID: "route-1", ScheduleUID: "daily"})
		}},
		{http.MethodPut, schedulesPath + "/route%2Fone%3F", `{"member_id":0,"vehicle_id":""}`, func(s *routing.RecurringRoutesService) ([]routing.RouteSchedule, error) {
			return s.UpdateRouteSchedule("route/one?", &routing.RouteScheduleUpdate{MemberID: &zero, VehicleID: &empty})
		}},
	} {
		t.Run(tc.method, func(t *testing.T) {
			service := routing.NewRecurringRoutesServiceWithOptions("sample", time.Second, "https://example.invalid/modules")
			calls := 0
			service.Client.Client.Transport = calendarTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.Method != tc.method || r.URL.Host != "example.invalid" || r.URL.EscapedPath() != tc.path {
					t.Errorf("unexpected request: %s %s", r.Method, r.URL.EscapedPath())
				}
				wantQuery := url.Values{"api_key": {"sample"}, "format": {"json"}}
				if !reflect.DeepEqual(r.URL.Query(), wantQuery) {
					t.Error("unexpected parameters")
				}
				var body []byte
				if r.Body != nil {
					var err error
					body, err = io.ReadAll(r.Body)
					if err != nil {
						t.Fatal(err)
					}
				}
				if tc.body == "" {
					if len(body) != 0 {
						t.Error("unexpected GET body")
					}
				} else {
					var got, want map[string]interface{}
					if r.Header.Get("Content-Type") != "application/json" || json.Unmarshal(body, &got) != nil || json.Unmarshal([]byte(tc.body), &want) != nil || !reflect.DeepEqual(got, want) {
						t.Errorf("unexpected JSON body %s", body)
					}
				}
				return calendarResponse(http.StatusOK, scheduleListJSON), nil
			})
			got, err := tc.call(service)
			if err != nil || len(got) != 2 || calls != 1 {
				t.Fatalf("got %v, error %v, calls %d", got, err, calls)
			}
			first, second := got[0], got[1]
			if first.RouteID != "route-1" || first.ScheduleUID != "daily" || first.MemberID == nil || *first.MemberID != 42 || first.VehicleID == nil || *first.VehicleID != "van-1" || second.VehicleID != nil || second.MemberID != nil {
				t.Error("incorrect schedule data")
			}
		})
	}
}

func TestRecurringRoutesErrors(t *testing.T) {
	service := routing.NewRecurringRoutesService("sample")
	service.Client.Client.Transport = calendarTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("invalid input reached transport")
		return nil, nil
	})
	for _, value := range []*routing.RouteSchedule{nil, {RouteID: "route-1"}, {ScheduleUID: "daily"}} {
		if got, err := service.CreateRouteSchedule(value); err == nil || got != nil {
			t.Fatal("expected invalid create error")
		}
	}
	for _, routeID := range []string{"", ".", ".."} {
		if got, err := service.UpdateRouteSchedule(routeID, &routing.RouteScheduleUpdate{}); err == nil || got != nil {
			t.Fatal("expected invalid route ID error")
		}
	}
	if got, err := service.UpdateRouteSchedule("route-1", nil); got != nil || err == nil {
		t.Fatal("expected missing update error")
	}
	failure := errors.New("offline failure")
	for _, tc := range []struct {
		status int
		body   string
		err    error
	}{
		{http.StatusOK, `{"data":[]}`, nil},
		{http.StatusBadRequest, "invalid", route4me.InvalidStatusCode},
		{0, "", failure},
	} {
		service.Client.Client.Transport = calendarTransport(func(*http.Request) (*http.Response, error) {
			if tc.status == 0 {
				return nil, tc.err
			}
			return calendarResponse(tc.status, tc.body), nil
		})
		got, err := service.ListRouteSchedules()
		if !errors.Is(err, tc.err) || (tc.err != nil && got != nil) || (tc.err == nil && (got == nil || len(got) != 0)) {
			t.Fatalf("status %d: got %v, error %v", tc.status, got, err)
		}
	}
	service.Client.Client.Transport = calendarTransport(func(*http.Request) (*http.Response, error) {
		return calendarResponse(http.StatusOK, "{"), nil
	})
	if got, err := service.ListRouteSchedules(); got != nil || err == nil {
		t.Error("expected a JSON decoding error")
	}
}

func recurringRoutesExample() *routing.RecurringRoutesService {
	service := routing.NewRecurringRoutesService("sample")
	service.Client.Client.Transport = calendarTransport(func(*http.Request) (*http.Response, error) {
		return calendarResponse(http.StatusOK, scheduleListJSON), nil
	})
	return service
}

func ExampleRecurringRoutesService_ListRouteSchedules() {
	assignments, err := recurringRoutesExample().ListRouteSchedules()
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, item := range assignments {
		fmt.Println(item.RouteID, item.ScheduleUID)
	}
	// Output:
	// route-1 daily
	// route-2 weekly
}

func ExampleRecurringRoutesService_CreateRouteSchedule() {
	assignments, err := recurringRoutesExample().CreateRouteSchedule(&routing.RouteSchedule{RouteID: "route-1", ScheduleUID: "daily"})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(assignments[0].ScheduleUID)
	// Output: daily
}

func ExampleRecurringRoutesService_UpdateRouteSchedule() {
	vehicleID := "van-1"
	assignments, err := recurringRoutesExample().UpdateRouteSchedule("route-1", &routing.RouteScheduleUpdate{VehicleID: &vehicleID})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(*assignments[0].VehicleID)
	// Output: van-1
}
