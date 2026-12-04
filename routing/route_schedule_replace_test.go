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

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/routing"
)

func TestRecurringRoutesReplace(t *testing.T) {
	member := int64(9007199254740993)
	zero, empty, uid, name, zone := 0, "", "weekly", "Replacement", "UTC"
	blacklist := []string{}
	full := &routing.RouteScheduleReplacement{
		RouteScheduleUpdate: routing.RouteScheduleUpdate{MemberID: &member, VehicleID: &empty, ScheduleUID: &uid},
		Name:                &name, ScheduleBlacklist: &blacklist, AdvanceInterval: &zero,
		AdvanceScheduleIntervalDays: &zero, Rule: json.RawMessage(`[{"mode":"weekly"}]`), Timezone: &zone,
	}
	for _, tc := range []struct {
		name, body, response string
		input                *routing.RouteScheduleReplacement
		wantCount            int
	}{
		{"all fields", `{"schedule_uid":"weekly","member_id":9007199254740993,"vehicle_id":"","name":"Replacement","schedule_blacklist":[],"advance_interval":0,"advance_schedule_interval_days":0,"schedule":[{"mode":"weekly"}],"timezone":"UTC"}`, routeDetailJSON, full, 1},
		{"string rule", `{"schedule":"daily"}`, `{"data":[` + routeDetailJSON + `,{"route_id":"r2"}]}`, &routing.RouteScheduleReplacement{Rule: json.RawMessage(`"daily"`)}, 2},
		{"omitted fields", "{}", `{"data":[]}`, &routing.RouteScheduleReplacement{}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := routing.NewRecurringRoutesService("sample")
			s.Client.Client.Transport = calendarTransport(func(r *http.Request) (*http.Response, error) {
				if r.Method != http.MethodPut || r.URL.Host != "wh.route4me.com" || r.URL.EscapedPath() != schedulesPath+"/replace/r%2F1%3F" ||
					!reflect.DeepEqual(r.URL.Query(), url.Values{"api_key": {"sample"}, "format": {"json"}}) || r.Header.Get("Content-Type") != "application/json" {
					t.Fatal("unexpected route schedule replacement request")
				}
				defer r.Body.Close()
				body, err := io.ReadAll(r.Body)
				var got, want map[string]json.RawMessage
				if err != nil || json.Unmarshal(body, &got) != nil || json.Unmarshal([]byte(tc.body), &want) != nil || !reflect.DeepEqual(got, want) {
					t.Fatalf("body = %q, err = %v", body, err)
				}
				return calendarResponse(200, tc.response), nil
			})
			rows, err := s.ReplaceRouteSchedule("r/1?", tc.input)
			if err != nil || rows == nil || len(rows) != tc.wantCount {
				t.Fatalf("replacement result = %+v, %v", rows, err)
			}
			if len(rows) > 0 && (rows[0].RouteID != "r1" || rows[0].Schedule == nil || rows[0].MemberID == nil || *rows[0].MemberID != member) {
				t.Fatal("replacement response lost assignment details")
			}
			if len(rows) == 2 && rows[1].RouteID != "r2" {
				t.Fatal("replacement response changed record order")
			}
		})
	}
}

func TestRecurringRoutesReplaceErrors(t *testing.T) {
	s := routing.NewRecurringRoutesService("sample")
	s.Client.Client.Transport = calendarTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("invalid input reached transport")
		return nil, nil
	})
	for _, id := range []string{"", ".", ".."} {
		if rows, err := s.ReplaceRouteSchedule(id, &routing.RouteScheduleReplacement{}); rows != nil || err == nil {
			t.Fatal("expected invalid route ID")
		}
	}
	if rows, err := s.ReplaceRouteSchedule("r1", nil); rows != nil || err == nil {
		t.Fatal("expected missing replacement error")
	}
	for _, tc := range []struct {
		status int
		body   string
	}{
		{200, `{"data":"unexpected"}`}, {406, `{"errors":["invalid schedule"]}`}, {503, "unavailable"},
	} {
		s.Client.Client.Transport = calendarTransport(func(r *http.Request) (*http.Response, error) {
			defer r.Body.Close()
			return calendarResponse(tc.status, tc.body), nil
		})
		rows, err := s.ReplaceRouteSchedule("r1", &routing.RouteScheduleReplacement{})
		if rows != nil || err == nil || (tc.status == 406 && err.Error() != "invalid schedule") || (tc.status == 503 && !errors.Is(err, route4me.InvalidStatusCode)) {
			t.Fatalf("unexpected error response %v, %v", rows, err)
		}
	}
}

func ExampleRecurringRoutesService_ReplaceRouteSchedule() {
	s := routing.NewRecurringRoutesService("sample")
	s.Client.Client.Transport = calendarTransport(func(r *http.Request) (*http.Response, error) {
		defer r.Body.Close()
		return calendarResponse(200, `{"data":[{"route_id":"north","schedule_uid":"weekday"}]}`), nil
	})
	uid := "weekday"
	assignments, err := s.ReplaceRouteSchedule("north", &routing.RouteScheduleReplacement{
		RouteScheduleUpdate: routing.RouteScheduleUpdate{ScheduleUID: &uid},
		Rule:                json.RawMessage(`[{"enabled":true,"mode":"daily","daily":{"every":1}}]`),
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, assignment := range assignments {
		fmt.Println(assignment.RouteID, assignment.ScheduleUID)
	}
	// Output: north weekday
}
