package routing_test

import (
	"fmt"
	"net/http"
	"net/url"

	"github.com/route4me/route4me-go-sdk/routing"
)

func ExampleService_GetRoute() {
	service, _ := newOptimizationFixture(http.MethodGet, "/api.v4/route.php",
		url.Values{"route_id": {"route-a"}}, "", `{"route_id":"route-a","parameters":{"route_name":"Morning"}}`)

	route, err := service.GetRoute(&routing.RouteQuery{ID: "route-a"})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(route.ID, route.Parameters.Name)
	// Output: route-a Morning
}

func ExampleService_UpdateRoute() {
	service, _ := newOptimizationFixture(http.MethodPut, "/api.v4/route.php",
		url.Values{"route_id": {"route-a"}},
		`{"route_id":"route-a","parameters":{"route_name":"Afternoon"},"links":{}}`,
		`{"route_id":"route-a","parameters":{"route_name":"Afternoon"}}`)

	route := &routing.Route{ID: "route-a"}
	route.Parameters.Name = "Afternoon"
	updated, err := service.UpdateRoute(route)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(updated.ID, updated.Parameters.Name)
	// Output: route-a Afternoon
}

func ExampleService_DuplicateRoute() {
	service, duplicate := newOptimizationFixture(http.MethodGet, "/actions/duplicate_route.php",
		url.Values{"route_id": {"route-a"}, "to": {"none"}}, "",
		`{"success":true,"optimization_problem_id":"problem-b"}`)
	_, result := newOptimizationFixture(http.MethodGet, "/api.v4/optimization_problem.php",
		url.Values{"optimization_problem_id": {"problem-b"}, "wait_for_final_state": {"1"}}, "",
		`{"routes":[{"route_id":"route-b"}]}`)
	service.Client.Client.Transport = calendarTransport(func(request *http.Request) (*http.Response, error) {
		if duplicate.calls == 0 {
			return duplicate.RoundTrip(request)
		}
		return result.RoundTrip(request)
	})

	newID, err := service.DuplicateRoute("route-a")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(newID)
	// Output: route-b
}

func ExampleService_MergeRoutes() {
	service, _ := newNoteFixture(http.MethodPost, "/actions/merge_routes.php", nil, url.Values{
		"route_ids": {"route-a,route-b"}, "depot_address": {"North depot"},
		"depot_lat": {"40.1250"}, "depot_lng": {"-73.5000"}, "remove_origin": {"1"},
	}, `{"status":true}`)

	err := service.MergeRoutes(&routing.MergeRequest{
		RouteIDs: "route-a,route-b", DepotAddress: "North depot",
		DepotLatitude: 40.125, DepotLongitude: -73.5, RemoveOrigin: true,
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("Routes merged")
	// Output: Routes merged
}
