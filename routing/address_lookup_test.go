package routing_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/routing"
)

func TestRouteDestinationLookup(t *testing.T) {
	const destinationID = "9007199254740993"
	query := &routing.AddressQuery{RouteID: "route +&/東京", RouteDestinationID: destinationID, Notes: true}
	params := url.Values{"route_id": {query.RouteID}, "route_destination_id": {destinationID}, "notes": {"1"}}
	service, fixture := newOptimizationFixture(http.MethodGet, "/api.v4/address.php", params, "",
		`{"route_id":"route +&/東京","route_destination_id":9007199254740993,"alias":"Drop-off","custom_fields":{"door":"north"}}`)
	addr, err := service.GetAddress(query)
	if err != nil || addr == nil || addr.RouteID != query.RouteID || addr.RouteDestinationID.String() != destinationID || addr.Alias != "Drop-off" || addr.CustomFields["door"] != "north" {
		t.Fatalf("unexpected destination result: %v, %v", addr, err)
	}
	fixture.status, fixture.response = http.StatusNotFound, "no such destination"
	addr, err = service.GetAddress(query)
	if !errors.Is(err, route4me.InvalidStatusCode) || addr == nil || fixture.calls != 2 {
		t.Fatalf("unexpected missing destination result: %v, %v", addr, err)
	}
}

func ExampleService_GetAddress() {
	service, _ := newOptimizationFixture(http.MethodGet, "/api.v4/address.php",
		url.Values{"route_id": {"route-1"}, "route_destination_id": {"42"}}, "", `{"route_destination_id":42,"alias":"Warehouse"}`)
	addr, err := service.GetAddress(&routing.AddressQuery{RouteID: "route-1", RouteDestinationID: "42"})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(addr.RouteDestinationID, addr.Alias)
	// Output: 42 Warehouse
}
