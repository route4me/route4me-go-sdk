package routing_test

import (
	"fmt"
	"net/http"
	"net/url"

	"github.com/route4me/route4me-go-sdk/routing"
)

func ExampleService_ShareRoute() {
	query := url.Values{"route_id": {"route-one"}, "response_format": {"json"}}
	form := url.Values{"recipient_email": {"dispatcher@example.invalid"}}
	service, _ := newNoteFixture(http.MethodPost, "/actions/route/share_route.php", query, form, `{"status":true}`)
	if err := service.ShareRoute("route-one", "dispatcher@example.invalid"); err != nil {
		panic(err)
	}
	fmt.Println("Route shared")
	// Output: Route shared
}

func ExampleService_MoveDestinationToRoute() {
	form := url.Values{"to_route_id": {"route-two"}, "route_destination_id": {"101"}, "after_destination_id": {"205"}}
	service, fixture := newLegacyRouteMutationFixture(true, form, "", `{"success":true,"error":""}`)
	err := service.MoveDestinationToRoute(&routing.DestinationMoveRequest{
		ToRouteID: "route-two", RouteDestinationID: "101", AfterDestinationID: "205",
	})
	if err != nil {
		panic(err)
	}
	if fixture.calls != 1 || fixture.body.closed != 1 {
		panic("unexpected move request count or response closure")
	}
	fmt.Println("Destination moved")
	// Output: Destination moved
}

func ExampleService_MarkAddressAsVisited() {
	query := url.Values{"route_id": {"route-one"}, "address_id": {"101"}, "is_visited": {"1"}}
	service, _ := newOptimizationFixture(http.MethodPut, "/api/route/mark_address_visited.php", query, "{}", `{"status":true}`)
	ok, err := service.MarkAddressAsVisited(&routing.Address{RouteID: "route-one", RouteDestinationID: "101", IsVisited: true})
	if err != nil {
		panic(err)
	}
	fmt.Println(ok)
	// Output: true
}

func ExampleService_MarkAddressAsDeparted() {
	query := url.Values{"route_id": {"route-one"}, "address_id": {"101"}, "is_departed": {"1"}}
	service, _ := newOptimizationFixture(http.MethodPut, "/api/route/mark_address_departed.php", query, "{}", `{"status":true}`)
	ok, err := service.MarkAddressAsDeparted(&routing.Address{RouteID: "route-one", RouteDestinationID: "101", IsDeparted: true})
	if err != nil {
		panic(err)
	}
	fmt.Println(ok)
	// Output: true
}
