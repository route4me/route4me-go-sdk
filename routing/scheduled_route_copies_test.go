package routing_test

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/route4me/route4me-go-sdk/routing"
)

const copiesBasePath = "/modules/api/v5.0/recurring-routes/scheduled-routes"

func scheduledCopiesFixture(t *testing.T, method, path, body string, status int, response string) *routing.RecurringRoutesService {
	t.Helper()
	s := routing.NewRecurringRoutesService("sample")
	s.Client.Client.Transport = calendarTransport(func(r *http.Request) (*http.Response, error) {
		wantQuery := url.Values{"api_key": {"sample"}, "format": {"json"}}
		if r.Method != method || r.URL.Host != "wh.route4me.com" || r.URL.EscapedPath() != copiesBasePath+path || !reflect.DeepEqual(r.URL.Query(), wantQuery) {
			t.Fatal("unexpected scheduled-route copy request")
		}
		if method == http.MethodGet {
			if r.Body != http.NoBody || r.Header.Get("Content-Type") != "" {
				t.Fatal("unexpected copy status request body")
			}
		} else {
			defer r.Body.Close()
			data, err := io.ReadAll(r.Body)
			if err != nil || strings.TrimSpace(string(data)) != body || r.Header.Get("Content-Type") != "application/json" {
				t.Fatalf("request body = %q, error = %v", data, err)
			}
		}
		return calendarResponse(status, response), nil
	})
	return s
}

func TestRecurringRoutesCopyStatus(t *testing.T) {
	for _, tc := range []struct {
		response string
		want     bool
	}{
		{"false", false}, {"true", true}, {`{"status":false}`, false}, {`{"status":true}`, true},
	} {
		s := scheduledCopiesFixture(t, http.MethodGet, "/is-copy/r%2F1%3F", "", http.StatusOK, tc.response)
		got, err := s.IsScheduledRouteCopy("r/1?")
		if err != nil || got != tc.want {
			t.Fatalf("%s = %v, %v", tc.response, got, err)
		}
	}
	s := scheduledCopiesFixture(t, http.MethodGet, "/is-copy/r%2F1%3F", "", http.StatusOK, "{}")
	if ok, err := s.IsScheduledRouteCopy("r/1?"); ok || err == nil || err.Error() != "routing: missing scheduled route copy status" {
		t.Fatalf("missing status = %v, %v", ok, err)
	}
	for _, id := range []string{"", ".", ".."} {
		if ok, err := s.IsScheduledRouteCopy(id); ok || err == nil {
			t.Fatal("expected invalid route ID")
		}
	}
}

func TestRecurringRoutesGetCopies(t *testing.T) {
	const request = `{"route_id":"r1","schedule_id":"s1","route_date":"2025-01-02"}`
	const response = `{"parent_route_id":"r1","scheduled_routes":[{"schedule_uid":"s1","child_route_id":"child2","route_date":"2025-01-02"},{"schedule_uid":"s2","child_route_id":"child1","route_date":"2025-01-03"}]}`
	s := scheduledCopiesFixture(t, http.MethodPost, "/get-copies", request, http.StatusOK, response)
	got, err := s.GetScheduledRouteCopies(routing.ScheduledRouteCopiesQuery{RouteID: "r1", ScheduleID: "s1", RouteDate: "2025-01-02"})
	want := &routing.ScheduledRouteCopies{ParentRouteID: "r1", ScheduledRoutes: []routing.ScheduledRouteCopy{
		{ScheduleUID: "s1", ChildRouteID: "child2", RouteDate: "2025-01-02"}, {ScheduleUID: "s2", ChildRouteID: "child1", RouteDate: "2025-01-03"},
	}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("copies = %+v, err = %v", got, err)
	}
	q := routing.ScheduledRouteCopiesQuery{RouteID: "r1"}
	s = scheduledCopiesFixture(t, http.MethodPost, "/get-copies", `{"route_id":"r1"}`, http.StatusOK, `{"scheduled_routes":[]}`)
	if got, err := s.GetScheduledRouteCopies(q); err != nil || got == nil || got.ScheduledRoutes == nil || len(got.ScheduledRoutes) != 0 {
		t.Fatalf("empty copies = %+v, %v", got, err)
	}
	s = scheduledCopiesFixture(t, http.MethodPost, "/get-copies", `{"route_id":"r1"}`, http.StatusBadRequest, `{"errors":["invalid lookup"]}`)
	if got, err := s.GetScheduledRouteCopies(q); got != nil || err == nil || err.Error() != "invalid lookup" {
		t.Fatalf("invalid lookup = %+v, %v", got, err)
	}
}

func ExampleRecurringRoutesService_IsScheduledRouteCopy() {
	s := routing.NewRecurringRoutesService("sample")
	s.Client.Client.Transport = calendarTransport(func(*http.Request) (*http.Response, error) {
		return calendarResponse(http.StatusOK, "true"), nil
	})
	copied, err := s.IsScheduledRouteCopy("child-1")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(copied)
	// Output: true
}

func ExampleRecurringRoutesService_GetScheduledRouteCopies() {
	s := routing.NewRecurringRoutesService("sample")
	s.Client.Client.Transport = calendarTransport(func(*http.Request) (*http.Response, error) {
		return calendarResponse(http.StatusOK, `{"parent_route_id":"parent","scheduled_routes":[{"schedule_uid":"daily","child_route_id":"child-1","route_date":"2025-01-02"}]}`), nil
	})
	copies, err := s.GetScheduledRouteCopies(routing.ScheduledRouteCopiesQuery{RouteID: "parent", ScheduleID: "daily", RouteDate: "2025-01-02"})
	if err != nil {
		fmt.Println(err)
		return
	}
	if copies != nil {
		for _, item := range copies.ScheduledRoutes {
			fmt.Println(item.ChildRouteID, item.RouteDate)
		}
	}
	// Output: child-1 2025-01-02
}
