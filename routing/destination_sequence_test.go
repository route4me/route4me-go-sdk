package routing_test

import (
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"github.com/route4me/route4me-go-sdk/routing"
)

func ExampleService_SetDestinationSequence() {
	service, _ := newOptimizationFixture(http.MethodPut, "/api.v4/route.php",
		url.Values{"route_id": []string{"demo-route"}},
		`{"addresses":[{"route_destination_id":42,"sequence_no":2},{"route_destination_id":37,"sequence_no":1}]}`,
		`{"route_id":"demo-route","addresses":[{"route_destination_id":37,"sequence_no":1},{"route_destination_id":42,"sequence_no":2}]}`)

	route, err := service.SetDestinationSequence("demo-route", []routing.DestinationSequence{
		{RouteDestinationID: 42, SequenceNo: 2},
		{RouteDestinationID: 37, SequenceNo: 1},
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, stop := range route.Addresses {
		fmt.Println(stop.RouteDestinationID, stop.SequenceNo)
	}

	// Output:
	// 37 1
	// 42 2
}

// ResequenceRoute asks the v3 service to optimize the route for distance.
func ExampleService_ResequenceRoute() {
	service, _ := newOptimizationFixture(http.MethodGet, "/api.v3/route/reoptimize_2.php",
		url.Values{"route_id": []string{"demo-route"}, "optimize": []string{"Distance;"}},
		"", `{"status":true}`)

	ok, err := service.ResequenceRoute("demo-route")
	fmt.Println(ok, err)

	// Output:
	// true <nil>
}

func TestSetDestinationSequenceErrors(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{"rejected", http.StatusBadRequest, `{"errors":["unknown destination"]}`},
		{"invalid response", http.StatusOK, "{"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, fixture := newOptimizationFixture(http.MethodPut, "/api.v4/route.php",
				url.Values{"route_id": []string{"route/with + signs"}},
				`{"addresses":[{"route_destination_id":42,"sequence_no":0}]}`, tc.body)
			fixture.status = tc.status
			result, err := service.SetDestinationSequence("route/with + signs", []routing.DestinationSequence{{RouteDestinationID: 42}})
			if err == nil || result != nil || fixture.calls != 1 {
				t.Fatalf("got route %v, error %v, requests %d", result, err, fixture.calls)
			}
			if tc.status == http.StatusBadRequest && err.Error() != "unknown destination" {
				t.Fatalf("got error %v", err)
			}
		})
	}

	service, fixture := newOptimizationFixture(http.MethodPut, "/api.v4/route.php", nil, "", "")
	if _, err := service.SetDestinationSequence("", []routing.DestinationSequence{{RouteDestinationID: 42}}); err == nil {
		t.Fatal("accepted an empty route ID")
	}
	if _, err := service.SetDestinationSequence("example", nil); err == nil {
		t.Fatal("accepted an empty list of positions")
	}
	if fixture.calls != 0 {
		t.Fatalf("invalid arguments sent %d requests", fixture.calls)
	}
}
