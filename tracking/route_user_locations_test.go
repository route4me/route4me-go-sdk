package tracking_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/route4me/route4me-go-sdk/tracking"
)

func TestUserLocationsForRoute(t *testing.T) {
	const route = "route/? +&"
	const response = `{"b":{"member_data":{"member_id":"9007199254740993"},"from_cache":true,"tracking":[{"route_id":"other"},{"route_id":"route/? +&","device_id":"second"},{"route_id":"ROUTE/? +&"},{"route_id":"route/? +&","device_id":"last"}]},"a":{"member_data":{"member_id":17},"tracking":{"route_id":"route/? +&","device_id":"first"}},"c":{"tracking":null},"d":{"tracking":{"route_id":"other"}}}`
	service, done := userLocationFixture("", http.StatusOK, response)
	defer done()
	locations, err := service.GetUserLocationsForRoute(route)
	if err != nil || len(locations) != 2 {
		t.Fatalf("route lookup returned %d members, %v", len(locations), err)
	}
	first, second := locations[0], locations[1]
	if first.Member.ID != "17" || len(first.Tracking) != 1 || first.Tracking[0].DeviceID != "first" ||
		second.Member.ID != "9007199254740993" || !second.FromCache || len(second.Tracking) != 2 ||
		second.Tracking[0].DeviceID != "second" || second.Tracking[1].DeviceID != "last" {
		t.Fatalf("unexpected members or positions: %+v", locations)
	}
	for _, tc := range []struct {
		status int
		body   string
		failed bool
	}{{200, `[{"tracking":{"route_id":"other"}},{"tracking":[]}]`, false}, {200, "null", false},
		{200, "{}", false}, {200, "{", true}, {503, `{"errors":["unavailable"]}`, true}} {
		func() {
			service, done := userLocationFixture("", tc.status, tc.body)
			defer done()
			matches, err := service.GetUserLocationsForRoute(route)
			if (err != nil) != tc.failed || len(matches) != 0 || (matches == nil) != tc.failed {
				t.Errorf("response %q: matches %+v, err %v", tc.body, matches, err)
			}
		}()
	}
	if matches, err := (&tracking.Service{}).GetUserLocationsForRoute(""); err == nil || matches != nil {
		t.Fatal("empty route ID should fail before contacting a server")
	}
}

func TestRoutePositionResultsAreIndependent(t *testing.T) {
	service, done := userLocationFixture("", http.StatusOK, `[{"tracking":[{"route_id":"selected","device_id":"device"},{"route_id":"selected","device_id":"device"}]}]`)
	defer done()
	first, err := service.GetUserLocationsForRoute("selected")
	if err != nil || len(first) != 1 || len(first[0].Tracking) != 2 {
		t.Fatalf("first lookup returned %+v, %v", first, err)
	}
	first[0].Tracking[0].DeviceID = "changed"
	second, err := service.GetUserLocationsForRoute("selected")
	if err != nil || len(second) != 1 || len(second[0].Tracking) != 2 || second[0].Tracking[0].DeviceID != "device" {
		t.Fatalf("second lookup returned %+v, %v", second, err)
	}
}

func ExampleService_GetUserLocationsForRoute() {
	service, done := userLocationFixture("", http.StatusOK, `[{"member_data":{"member_id":42},"tracking":[{"route_id":"north","device_id":"van-a"},{"route_id":"south","device_id":"van-b"}]}]`)
	defer done()
	locations, err := service.GetUserLocationsForRoute("north")
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, location := range locations {
		for _, position := range location.Tracking {
			fmt.Println(location.Member.ID, position.DeviceID)
		}
	}
	// Output: 42 van-a
}
