package routing_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"testing"

	"github.com/route4me/route4me-go-sdk/routing"
)

func TestRecurringRoutesCreateMaster(t *testing.T) {
	s := routing.NewRecurringRoutesService("sample")
	s.Client.Client.Transport = calendarTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("missing route ID reached transport")
		return nil, nil
	})
	for _, input := range []*routing.MasterRouteRequest{nil, {}} {
		if got, err := s.CreateMasterRoute(input); got != nil || err == nil {
			t.Fatal("expected a missing route ID error")
		}
	}
	zero, async, empty, uid := 0, false, "", "daily"
	dates := []string{}
	member := int64(9007199254740993)
	full := &routing.MasterRouteRequest{
		RouteID: "r1", RouteName: &empty, Sync: &async,
		RouteScheduleReplacement: routing.RouteScheduleReplacement{
			RouteScheduleUpdate: routing.RouteScheduleUpdate{ScheduleUID: &uid, MemberID: &member, VehicleID: &empty},
			AdvanceInterval:     &zero, ScheduleBlacklist: &dates, Rule: json.RawMessage(`"daily"`),
		},
	}
	for _, tc := range []struct {
		body, response string
		input          *routing.MasterRouteRequest
		status         bool
		detail         bool
	}{
		{`{"route_id":"r1","route_name":"","sync":false,"schedule_uid":"daily","member_id":9007199254740993,"vehicle_id":"","advance_interval":0,"schedule_blacklist":[],"schedule":"daily"}`, `{"status":true,"data":` + routeDetailJSON + `}`, full, true, true},
		{`{"route_id":"r1"}`, "true", &routing.MasterRouteRequest{RouteID: "r1"}, true, false},
		{`{"route_id":"r1"}`, `{"status":false}`, &routing.MasterRouteRequest{RouteID: "r1"}, false, false},
	} {
		calls := 0
		s.Client.Client.Transport = calendarTransport(func(r *http.Request) (*http.Response, error) {
			calls++
			if r.Method != http.MethodPost || r.URL.Host != "wh.route4me.com" || r.URL.Path != "/modules/api/v5.0/recurring-routes/master-routes" ||
				!reflect.DeepEqual(r.URL.Query(), url.Values{"api_key": {"sample"}, "format": {"json"}}) || r.Header.Get("Content-Type") != "application/json" {
				t.Fatal("unexpected master route request")
			}
			defer r.Body.Close()
			body, err := io.ReadAll(r.Body)
			var got, want map[string]json.RawMessage
			if err != nil || json.Unmarshal(body, &got) != nil || json.Unmarshal([]byte(tc.body), &want) != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("body = %q, err = %v", body, err)
			}
			return calendarResponse(200, tc.response), nil
		})
		result, err := s.CreateMasterRoute(tc.input)
		if err != nil || result == nil || calls != 1 || result.Status != tc.status || (result.Data != nil) != tc.detail {
			t.Fatalf("creation = %+v, calls %d, err %v", result, calls, err)
		}
		if tc.detail && (result.Data.RouteID != "r1" || result.Data.Schedule == nil || result.Data.MemberID == nil || *result.Data.MemberID != member) {
			t.Fatal("creation lost returned assignment data")
		}
	}
	for _, body := range []string{"{}", "null", `{"status":"invalid"}`, "{"} {
		s.Client.Client.Transport = calendarTransport(func(r *http.Request) (*http.Response, error) {
			defer r.Body.Close()
			return calendarResponse(200, body), nil
		})
		if result, err := s.CreateMasterRoute(full); result != nil || err == nil {
			t.Fatalf("invalid acknowledgement = %v, %v", result, err)
		}
	}
}

func TestRecurringRoutesDeleteDefinition(t *testing.T) {
	s := routing.NewRecurringRoutesService("sample")
	for _, withRoutes := range []bool{false, true} {
		s.Client.Client.Transport = calendarTransport(func(r *http.Request) (*http.Response, error) {
			want := url.Values{"api_key": {"sample"}, "format": {"json"}, "with_routes": {strconv.FormatBool(withRoutes)}}
			if r.Method != http.MethodDelete || r.URL.Host != "wh.route4me.com" || r.URL.EscapedPath() != definitionsPath+"/a%2Fb%3F" ||
				!reflect.DeepEqual(r.URL.Query(), want) || r.Body != http.NoBody || r.ContentLength != 0 {
				t.Fatal("unexpected schedule deletion request")
			}
			return calendarResponse(200, definitionsJSON), nil
		})
		result, err := s.DeleteSchedule("a/b?", withRoutes)
		if err != nil || len(result) != 2 || result[0].ScheduleUID != "daily" {
			t.Fatalf("deleted schedule response = %+v, %v", result, err)
		}
	}
	s.Client.Client.Transport = calendarTransport(func(*http.Request) (*http.Response, error) {
		return calendarResponse(404, `{"errors":["unknown schedule"]}`), nil
	})
	if result, err := s.DeleteSchedule("missing", false); result != nil || err == nil || err.Error() != "unknown schedule" {
		t.Fatalf("deletion error = %+v, %v", result, err)
	}
	s.Client.Client.Transport = calendarTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("invalid schedule reached the transport")
		return nil, nil
	})
	for _, uid := range []string{"", ".", ".."} {
		if result, err := s.DeleteSchedule(uid, true); result != nil || err == nil {
			t.Fatal("expected invalid schedule UID")
		}
	}
}

func ExampleRecurringRoutesService_CreateMasterRoute() {
	s := routing.NewRecurringRoutesService("sample")
	s.Client.Client.Transport = calendarTransport(func(r *http.Request) (*http.Response, error) {
		defer r.Body.Close()
		return calendarResponse(200, `{"status":true}`), nil
	})
	uid := "daily"
	result, err := s.CreateMasterRoute(&routing.MasterRouteRequest{
		RouteID: "north",
		RouteScheduleReplacement: routing.RouteScheduleReplacement{
			RouteScheduleUpdate: routing.RouteScheduleUpdate{ScheduleUID: &uid},
		},
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(result.Status)
	// Output: true
}

func ExampleRecurringRoutesService_DeleteSchedule() {
	s := routing.NewRecurringRoutesService("sample")
	s.Client.Client.Transport = calendarTransport(func(*http.Request) (*http.Response, error) {
		return calendarResponse(200, `{"data":[]}`), nil
	})
	// Keep the routes associated with the schedule.
	rows, err := s.DeleteSchedule("daily", false)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(len(rows))
	// Output: 0
}
