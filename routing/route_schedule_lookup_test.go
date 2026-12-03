package routing_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/routing"
)

const routeDetailJSON = `{"route_id":"r1","route_name":"North","schedule_uid":"a","member_id":9007199254740993,"vehicle_id":"v1","schedule":{"name":"Weekdays","schedule":[{"mode":"daily"}]}}`

func scheduleLookupFixture(t *testing.T, suffix string, dates url.Values, status int, body string) *routing.RecurringRoutesService {
	t.Helper()
	s := routing.NewRecurringRoutesServiceWithOptions("sample", time.Second, "https://example.invalid/modules")
	want := url.Values{"api_key": {"sample"}, "format": {"json"}}
	for k, v := range dates {
		want[k] = v
	}
	s.Client.Client.Transport = calendarTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "example.invalid" || r.Method != http.MethodGet || r.URL.EscapedPath() != schedulesPath+"/r%2F1%3F"+suffix || !reflect.DeepEqual(r.URL.Query(), want) || r.Body != http.NoBody {
			t.Fatal("unexpected route schedule lookup request")
		}
		return calendarResponse(status, body), nil
	})
	return s
}

func TestRecurringRoutesLookup(t *testing.T) {
	for _, tc := range []struct {
		body    string
		count   int
		wantNil bool
	}{
		{routeDetailJSON, 1, false},
		{`{"data":[` + routeDetailJSON + `,{"route_id":"r2"}]}`, 2, false},
		{`{"data":[]}`, 0, false},
		{`{"data":null}`, 0, true},
		{"null", 0, true},
	} {
		result, err := scheduleLookupFixture(t, "", nil, 200, tc.body).GetRouteSchedule("r/1?")
		if err != nil || len(result) != tc.count || (result == nil) != tc.wantNil {
			t.Fatalf("lookup = %+v, %v", result, err)
		}
		if len(result) > 0 {
			row := result[0]
			if row.RouteID != "r1" || row.RouteName != "North" || row.ScheduleUID != "a" || row.MemberID == nil || *row.MemberID != 9007199254740993 ||
				row.VehicleID == nil || *row.VehicleID != "v1" || row.Schedule == nil || row.Schedule.Name == nil || *row.Schedule.Name != "Weekdays" || string(row.Schedule.Rule) != `[{"mode":"daily"}]` {
				t.Fatalf("assignment = %+v", row)
			}
		}
		if len(result) > 1 && (result[1].RouteID != "r2" || result[1].Schedule != nil) {
			t.Fatal("unexpected second assignment")
		}
	}
	s := scheduleLookupFixture(t, "", nil, 200, `{"data":"bad"}`)
	if rows, err := s.GetRouteSchedule("r/1?"); rows != nil || err == nil {
		t.Fatal("expected invalid response error")
	}
	s = scheduleLookupFixture(t, "", nil, 400, `{"errors":["invalid route"]}`)
	if rows, err := s.GetRouteSchedule("r/1?"); rows != nil || err == nil || err.Error() != "invalid route" {
		t.Fatalf("API error = %v, %v", rows, err)
	}
}

func TestRecurringRoutesPreview(t *testing.T) {
	const response = `{"version":"v1","dates":[{"date":"2025-03-30","scheduled":true,"created":true,"excluded":false},{"date":"2025-03-31","scheduled":false,"created":false,"excluded":true}]}`
	dates := url.Values{"start": {"2025-03-30"}, "end": {"2025-03-31"}}
	want := &routing.RouteSchedulePreview{Version: "v1", Dates: []routing.RouteSchedulePreviewDate{
		{Date: "2025-03-30", Scheduled: true, Created: true}, {Date: "2025-03-31", Excluded: true},
	}}
	result, err := scheduleLookupFixture(t, "/preview", dates, 200, response).GetRouteSchedulePreview("r/1?", "2025-03-30", "2025-03-31")
	if err != nil || !reflect.DeepEqual(result, want) {
		t.Fatalf("preview = %+v, err = %v", result, err)
	}
	s := scheduleLookupFixture(t, "/preview", nil, 200, `{"dates":[]}`)
	result, err = s.GetRouteSchedulePreview("r/1?", "", "")
	if err != nil || result == nil || result.Dates == nil || len(result.Dates) != 0 {
		t.Fatalf("empty preview = %+v, err = %v", result, err)
	}
	s = scheduleLookupFixture(t, "/preview", nil, 503, "unavailable")
	if got, err := s.GetRouteSchedulePreview("r/1?", "", ""); got != nil || !errors.Is(err, route4me.InvalidStatusCode) {
		t.Fatalf("HTTP error = %v, %v", got, err)
	}
	for _, id := range []string{"", ".", ".."} {
		if got, err := s.GetRouteSchedule(id); got != nil || err == nil {
			t.Fatal("expected invalid lookup ID")
		}
		if got, err := s.GetRouteSchedulePreview(id, "", ""); got != nil || err == nil {
			t.Fatal("expected invalid preview ID")
		}
	}
}

func ExampleRecurringRoutesService_GetRouteSchedule() {
	s := routing.NewRecurringRoutesService("sample")
	s.Client.Client.Transport = calendarTransport(func(*http.Request) (*http.Response, error) {
		return calendarResponse(http.StatusOK, `{"data":[`+routeDetailJSON+`]}`), nil
	})
	records, err := s.GetRouteSchedule("r1")
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, assignment := range records {
		fmt.Println(assignment.RouteName, assignment.ScheduleUID)
	}
	// Output: North a
}

func ExampleRecurringRoutesService_GetRouteSchedulePreview() {
	s := routing.NewRecurringRoutesService("sample")
	s.Client.Client.Transport = calendarTransport(func(*http.Request) (*http.Response, error) {
		return calendarResponse(http.StatusOK, `{"dates":[{"date":"2025-03-30","scheduled":true}]}`), nil
	})
	preview, err := s.GetRouteSchedulePreview("r1", "2025-03-30", "2025-03-31")
	if err != nil {
		fmt.Println(err)
		return
	}
	if preview != nil {
		for _, day := range preview.Dates {
			fmt.Println(day.Date, day.Scheduled)
		}
	}
	// Output: 2025-03-30 true
}
