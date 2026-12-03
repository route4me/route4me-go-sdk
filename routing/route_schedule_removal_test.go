package routing_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/routing"
)

func removalFixture(t *testing.T, suffix string, status int, body string) *routing.RecurringRoutesService {
	t.Helper()
	s := routing.NewRecurringRoutesServiceWithOptions("sample", route4me.DefaultTimeout, "https://example.invalid/modules")
	s.Client.Client.Transport = calendarTransport(func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodDelete || r.URL.Host != "example.invalid" || r.URL.EscapedPath() != schedulesPath+"/route%2Fone%3F"+suffix ||
			!reflect.DeepEqual(r.URL.Query(), url.Values{"api_key": {"sample"}, "format": {"json"}}) || r.Body != http.NoBody || r.ContentLength != 0 || r.Header.Get("Content-Type") != "" {
			t.Fatal("unexpected route-schedule deletion request")
		}
		return calendarResponse(status, body), nil
	})
	return s
}

func TestRecurringRoutesDeleteAssignments(t *testing.T) {
	for _, tc := range []struct {
		body string
		want bool
	}{
		{"true", true}, {"false", false}, {`{"status":true}`, true}, {`{"status":false}`, false},
	} {
		s := removalFixture(t, "", http.StatusOK, tc.body)
		got, err := s.DeleteRouteSchedules("route/one?")
		if err != nil || got != tc.want {
			t.Fatalf("response %s = %v, %v", tc.body, got, err)
		}
	}
	for _, body := range []string{"null", "{}", `{"status":null}`, `{"status":"true"}`, "[]", "{"} {
		s := removalFixture(t, "", http.StatusOK, body)
		if got, err := s.DeleteRouteSchedules("route/one?"); got || err == nil {
			t.Fatalf("unexpected success for %s", body)
		}
	}
	s := removalFixture(t, "", http.StatusBadRequest, `{"errors":["no assignments"]}`)
	if got, err := s.DeleteRouteSchedules("route/one?"); got || err == nil || err.Error() != "no assignments" {
		t.Fatalf("error response = %v, %v", got, err)
	}
}

func TestRecurringRoutesDeleteAssignmentItems(t *testing.T) {
	s := removalFixture(t, "/items", http.StatusOK, scheduleListJSON)
	result, err := s.DeleteRouteScheduleItems("route/one?")
	if err != nil || result == nil || len(result.Data) != 2 || result.Data[0].RouteID != "route-1" || result.Status != nil {
		t.Fatalf("list response = %+v, %v", result, err)
	}
	s = removalFixture(t, "/items", http.StatusOK, `{"status":false}`)
	result, err = s.DeleteRouteScheduleItems("route/one?")
	if err != nil || result == nil || result.Status == nil || *result.Status || result.Data != nil {
		t.Fatalf("status response = %+v, %v", result, err)
	}
	s = removalFixture(t, "/items", http.StatusOK, "{")
	if result, err := s.DeleteRouteScheduleItems("route/one?"); result != nil || err == nil {
		t.Fatal("expected a JSON error")
	}
	s = removalFixture(t, "/items", http.StatusServiceUnavailable, "unavailable")
	if result, err := s.DeleteRouteScheduleItems("route/one?"); result != nil || !errors.Is(err, route4me.InvalidStatusCode) {
		t.Fatalf("HTTP error = %+v, %v", result, err)
	}
}

func TestRecurringRoutesDeleteInvalidRoute(t *testing.T) {
	s := routing.NewRecurringRoutesService("sample")
	s.Client.Client.Transport = calendarTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("invalid route ID reached the transport")
		return nil, nil
	})
	for _, id := range []string{"", ".", ".."} {
		if ok, err := s.DeleteRouteSchedules(id); ok || err == nil {
			t.Fatal("expected invalid route ID")
		}
		if items, err := s.DeleteRouteScheduleItems(id); items != nil || err == nil {
			t.Fatal("expected invalid route ID")
		}
	}
}

func ExampleRecurringRoutesService_DeleteRouteSchedules() {
	s := routing.NewRecurringRoutesService("sample")
	s.Client.Client.Transport = calendarTransport(func(*http.Request) (*http.Response, error) {
		return calendarResponse(http.StatusOK, `{"status":true}`), nil
	})
	ok, err := s.DeleteRouteSchedules("route-1")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(ok)
	// Output: true
}

func ExampleRecurringRoutesService_DeleteRouteScheduleItems() {
	s := routing.NewRecurringRoutesService("sample")
	s.Client.Client.Transport = calendarTransport(func(*http.Request) (*http.Response, error) {
		return calendarResponse(http.StatusOK, `{"data":[]}`), nil
	})
	result, err := s.DeleteRouteScheduleItems("route-1")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(len(result.Data))
	// Output: 0
}
