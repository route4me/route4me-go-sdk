package routing_test

import (
	"fmt"
	"net/http"
	"net/url"

	"github.com/route4me/route4me-go-sdk/routing"
)

// These examples substitute an in-memory HTTP transport before invoking any
// method. In an application, use the route service configured for your account.
func ExampleService_AddRouteDestinations() {
	service, _ := newOptimizationFixture(http.MethodPut, "/api.v4/route.php", url.Values{"route_id": {"r1"}},
		`{"RouteID":"r1","addresses":[{"address":"Example stop","lat":40.75,"lng":-73.99}]}`,
		`{"addresses":[{"address":"Example stop","route_destination_id":42}]}`)
	result, err := service.AddRouteDestinations("r1", []routing.Address{{AddressString: "Example stop", Latitude: 40.75, Longitude: -73.99}})
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, stop := range result.Addresses {
		fmt.Println(stop.RouteDestinationID, stop.AddressString)
	}
	// Output: 42 Example stop
}

func ExampleService_DeleteRoutes() {
	service, _ := newOptimizationFixture(http.MethodDelete, "/api.v4/route.php", url.Values{"route_id": {"r1,r2"}},
		`{"RouteID":"r1,r2"}`, `{"deleted":true,"route_ids":["r1","r2"]}`)
	result, err := service.DeleteRoutes("r1", "r2")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(result.Deleted, result.RouteIDs)
	// Output: true [r1 r2]
}

func ExampleService_RemoveRouteDestination() {
	service, _ := newOptimizationFixture(http.MethodDelete, "/api.v4/route.php",
		url.Values{"route_id": {"r1"}, "route_destination_id": {"42"}},
		`{"RouteID":"r1","RouteDestinationID":"42"}`, `{"deleted":true}`)
	deleted, err := service.RemoveRouteDestination("r1", "42")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(deleted)
	// Output: true
}

func ExampleService_DeleteAddress() {
	service, _ := newOptimizationFixture(http.MethodDelete, "/api.v4/address.php",
		url.Values{"optimization_problem_id": {"problem1"}, "route_destination_id": {"42"}},
		`{"OptimizationProblemID":"problem1","RouteDestinationID":42}`, `{"deleted":true,"route_destination_id":42}`)
	destinationID, err := service.DeleteAddress("problem1", "42")
	if err != nil {
		fmt.Println(err)
		return
	}
	if destinationID != nil {
		fmt.Println(destinationID.String())
	}
	// Output: 42
}
