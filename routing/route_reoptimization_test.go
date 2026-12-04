package routing_test

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/utils"
)

func TestReoptimizeRoute(t *testing.T) {
	yes, no := true, false
	for _, tc := range []struct {
		remaining *bool
		wire      string
	}{{nil, ""}, {&yes, "1"}, {&no, "0"}} {
		query := url.Values{"route_id": {"route +/?"}, "reoptimize": {"1"}}
		if tc.remaining != nil {
			query.Set("remaining", tc.wire)
		}
		service, fixture := newOptimizationFixture(http.MethodPut, "/api.v4/route.php", query,
			`{"parameters":{"route_time":0,"disable_optimization":false}}`, `{"route_id":"updated"}`)
		route, err := service.ReoptimizeRoute("route +/?", tc.remaining, []byte(`{"route_time":0,"disable_optimization":false}`))
		if err != nil || route == nil || route.ID != "updated" || fixture.calls != 1 {
			t.Fatalf("reoptimization returned %+v, %v (requests %d)", route, err, fixture.calls)
		}
	}
}

func TestRouteReoptimizationErrors(t *testing.T) {
	query := url.Values{"route_id": {"route"}, "reoptimize": {"1"}}
	service, fixture := newOptimizationFixture(http.MethodPut, "/api.v4/route.php", query, "{}", "null")
	if route, err := service.ReoptimizeRoute("route", nil, nil); err == nil || route != nil || fixture.calls != 1 {
		t.Fatalf("null route %+v, %v", route, err)
	}
	for _, value := range []string{"null", "[]", "{", ""} {
		if _, err := service.ReoptimizeRoute("route", nil, []byte(value)); err == nil {
			t.Fatalf("accepted non-object %q", value)
		}
	}
	if _, err := service.ReoptimizeRoute("", nil, nil); err == nil || fixture.calls != 1 {
		t.Fatal("invalid arguments sent a request")
	}
	for _, tc := range []struct {
		body   string
		failed bool
	}{{`{"status":false}`, true}, {`{}`, false}, {"invalid", false}} {
		service, fixture := newOptimizationFixture(http.MethodPut, "/api.v4/route.php", url.Values{"route_id": {"route"}},
			`{"disable_optimization":"0","optimize":"Distance"}`, tc.body)
		if ok, err := service.OptimizeRouteByCriteria("route", "Distance"); err == nil || ok ||
			errors.Is(err, utils.ErrOperationFailed) != tc.failed || fixture.calls != 1 {
			t.Fatalf("status body %s returned %t, %v", tc.body, ok, err)
		}
	}
}

func TestRouteReoptimizationRedirect(t *testing.T) {
	service, _ := newOptimizationFixture(http.MethodPut, "/api.v4/route.php", nil, "", "")
	calls := 0
	service.Client.Client.Transport = calendarTransport(func(req *http.Request) (*http.Response, error) {
		req.Body.Close()
		calls++
		return &http.Response{StatusCode: http.StatusTemporaryRedirect, Header: http.Header{"Location": {"/another-route"}},
			Body: io.NopCloser(strings.NewReader("redirect")), Request: req}, nil
	})
	if _, err := service.ReoptimizeRoute("route", nil, nil); !errors.Is(err, route4me.InvalidStatusCode) || calls != 1 {
		t.Fatalf("redirect made %d requests, error %v", calls, err)
	}
	if service.Client.Client.CheckRedirect != nil {
		t.Fatal("changed the configured redirect policy")
	}
}

func ExampleService_ReoptimizeRoute() {
	service, _ := newOptimizationFixture(http.MethodPut, "/api.v4/route.php",
		url.Values{"route_id": {"demo-route"}, "reoptimize": {"1"}, "remaining": {"1"}},
		"{}", `{"route_id":"demo-route"}`)
	remaining := true
	route, err := service.ReoptimizeRoute("demo-route", &remaining, nil)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(route.ID)
	// Output: demo-route
}

func ExampleService_OptimizeRouteByCriteria() {
	service, _ := newOptimizationFixture(http.MethodPut, "/api.v4/route.php",
		url.Values{"route_id": {"demo-route"}},
		`{"disable_optimization":"0","optimize":"TimeWithTraffic"}`, `{"status":true}`)
	ok, err := service.OptimizeRouteByCriteria("demo-route", "TimeWithTraffic")
	fmt.Println(ok, err)
	// Output: true <nil>
}
