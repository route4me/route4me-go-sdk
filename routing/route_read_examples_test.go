package routing_test

import (
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"github.com/route4me/route4me-go-sdk/routing"
)

func ExampleService_GetRouteDirections() {
	service, _ := newOptimizationFixture(http.MethodGet, "/api.v4/route.php",
		url.Values{"route_id": {"route-1"}, "directions": {"1"}, "travel_mode": {"Driving"}}, "",
		`{"route_id":"route-1","directions":[{"location":{"name":"Depot"},"steps":[{"directions":"Turn left","duration_sec":12}]}],"path":[{"lat":38.25,"lng":-121.5}]}`)
	result, err := service.GetRouteDirections(&routing.RouteQuery{ID: "route-1", TravelMode: routing.Driving})
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, leg := range result.Directions {
		for _, step := range leg.Steps {
			fmt.Println(step.Directions, step.DurationSec)
		}
	}
	for _, point := range result.Path {
		fmt.Println(point.Lat, point.Lng)
	}
	// Output:
	// Turn left 12
	// 38.25 -121.5
}

func ExampleService_GetRoute_pathPoints() {
	service, _ := newOptimizationFixture(http.MethodGet, "/api.v4/route.php",
		url.Values{"route_id": {"route-1"}, "route_path_output": {"Points"}}, "",
		`{"route_id":"route-1","addresses":[{"address":"Depot","path_to_next":[{"lat":38.25,"lng":-121.5},{"lat":38.26,"lng":-121.51}]}]}`)
	route, err := service.GetRoute(&routing.RouteQuery{ID: "route-1", PathOutput: routing.Points})
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, stop := range route.Addresses {
		for _, point := range stop.PathToNext {
			fmt.Println(point.Lat, point.Lng)
		}
	}
	// Output:
	// 38.25 -121.5
	// 38.26 -121.51
}

func ExampleService_GetTeamRoutes_search() {
	service, _ := newOptimizationFixture(http.MethodGet, "/api.v4/route.php",
		url.Values{"query": {"North & West"}, "limit": {"10"}, "offset": {"20"}}, "",
		`[{"route_id":"route-1"},{"route_id":"route-2"}]`)
	routes, err := service.GetTeamRoutes(&routing.RouteQuery{Query: "North & West", Limit: 10, Offset: 20})
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, route := range routes {
		fmt.Println(route.ID)
	}
	// Output:
	// route-1
	// route-2
}

func TestRouteDirectionDetails(t *testing.T) {
	params := &routing.RouteQuery{ID: "route-1"}
	query := url.Values{"route_id": {"route-1"}, "directions": {"1"}}
	for _, tc := range []struct {
		body    string
		status  int
		wantErr bool
	}{
		{`{"route_id":"route-1","path":[],"directions":null}`, http.StatusOK, false},
		{`{"directions":`, http.StatusOK, true},
		{`{"errors":["missing route"]}`, http.StatusNotFound, true},
	} {
		service, fixture := newOptimizationFixture(http.MethodGet, "/api.v4/route.php", query, "", tc.body)
		fixture.status = tc.status
		result, err := service.GetRouteDirections(params)
		if (err != nil) != tc.wantErr || fixture.calls != 1 || params.Directions {
			t.Fatalf("error = %v, calls = %d, caller directions = %v", err, fixture.calls, params.Directions)
		}
		if tc.wantErr && result != nil {
			t.Fatalf("unexpected result after failure: %#v", result)
		}
		if !tc.wantErr && (result == nil || result.ID != "route-1" || result.Path == nil || len(result.Path) != 0 || result.Directions != nil) {
			t.Fatalf("unexpected empty route details: %#v", result)
		}
	}
	service := &routing.Service{}
	for _, invalid := range []*routing.RouteQuery{nil, {}} {
		if result, err := service.GetRouteDirections(invalid); result != nil || err == nil {
			t.Fatal("expected an error for a missing route ID")
		}
	}
}
