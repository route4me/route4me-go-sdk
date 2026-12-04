package users_test

import (
	"errors"
	"fmt"
	"net/url"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/users"
)

func TestOAAccountDeviceRequests(t *testing.T) {
	zero, large, negative := int64(0), int64(9007199254740993), int64(-1)
	search := "fleet &+/?"
	device := users.OADeviceQuery{
		Offset: &zero, CreatedTimeFromTS: &negative, CreatedTimeTrimTS: &large,
		LastMovedAtFromTS: &zero, LastMovedAtTrimTS: &large,
		LastPositionReceivedFromTS: &negative, LastPositionReceivedTrimTS: &zero,
	}
	list := users.OADeviceListQuery{OADeviceQuery: device, Limit: &zero, Search: &search}
	bounds := url.Values{
		"offset": {"0"}, "created_time_from_ts": {"-1"}, "created_time_trim_ts": {"9007199254740993"},
		"last_moved_at_from_ts": {"0"}, "last_moved_at_trim_ts": {"9007199254740993"},
		"last_position_received_from_ts": {"-1"}, "last_position_received_trim_ts": {"0"},
	}
	listValues, _ := url.ParseQuery(bounds.Encode())
	listValues.Set("limit", "0")
	listValues.Set("search", search)
	accountValues, _ := url.ParseQuery(listValues.Encode())
	accountValues.Set("member_id", "9007199254740993")
	const opaque = "d/1?#"
	const path = "members/devices/d%2F1%3F%23"
	for _, tc := range []struct {
		path, body string
		query      url.Values
		call       func(*users.OAService) (*users.OAResponse, error)
	}{
		{"members/9007199254740993/devices", oaListBody, listValues, func(s *users.OAService) (*users.OAResponse, error) {
			return s.ListMemberDevices(large, &list)
		}},
		{"members/devices", oaListBody, accountValues, func(s *users.OAService) (*users.OAResponse, error) {
			return s.ListAccountDevices(&large, &list)
		}},
		{"members/devices", oaListBody, nil, func(s *users.OAService) (*users.OAResponse, error) {
			return s.ListAccountDevices(nil, nil)
		}},
		{path, oaListBody, bounds, func(s *users.OAService) (*users.OAResponse, error) {
			return s.GetMemberDevice(opaque, &device)
		}},
		{path + "/track", `[{"position":9007199254740993}]`, nil, func(s *users.OAService) (*users.OAResponse, error) {
			return s.GetMemberDeviceTrack(opaque)
		}},
		{path + "/stops/t%2F0%252F", `{"data":{"opaque":9007199254740993}}`, nil, func(s *users.OAService) (*users.OAResponse, error) {
			return s.GetMemberDeviceStop(opaque, "t/0%2F")
		}},
	} {
		for _, status := range []int{200, 302, 404} {
			service, calls, body := oaReadFixture(tc.path, tc.query, status, tc.body)
			result, err := tc.call(service)
			if result == nil || result.StatusCode != status || string(result.Body) != tc.body || *calls != 1 || !body.closed ||
				(status == 200 && err != nil) || (status != 200 && !errors.Is(err, route4me.InvalidStatusCode)) {
				t.Fatalf("%s: unexpected response for HTTP %d", tc.path, status)
			}
		}
	}
}

func TestOAAccountDeviceValidation(t *testing.T) {
	service, calls, _ := oaListFixture("unused", nil, 200)
	check := func(result *users.OAResponse, err error) {
		t.Helper()
		if result != nil || err == nil || *calls != 0 {
			t.Fatal("invalid device request reached transport")
		}
	}
	for _, id := range []string{"", ".", ".."} {
		check(service.GetMemberDevice(id, nil))
		check(service.GetMemberDeviceTrack(id))
		check(service.GetMemberDeviceStop(id, "timestamp"))
		check(service.GetMemberDeviceStop("device", id))
	}
	service.Client.APIKey = ""
	check(service.ListMemberDevices(10, nil))
	check(service.ListAccountDevices(nil, nil))
}

func ExampleOAService_ListMemberDevices() {
	service, _, _ := oaListFixture("members/42/devices", nil, 200)
	printOAListLength(service.ListMemberDevices(42, nil))
	// Output: 1
}

func ExampleOAService_ListAccountDevices() {
	memberID := int64(42)
	service, _, _ := oaListFixture("members/devices", url.Values{"member_id": {"42"}}, 200)
	printOAListLength(service.ListAccountDevices(&memberID, nil))
	// Output: 1
}

func ExampleOAService_GetMemberDevice() {
	service, _, _ := oaListFixture("members/devices/unit", nil, 200)
	printOAListLength(service.GetMemberDevice("unit", nil))
	// Output: 1
}

func ExampleOAService_GetMemberDeviceTrack() {
	service, _, _ := oaReadFixture("members/devices/unit/track", nil, 200, "[]")
	result, err := service.GetMemberDeviceTrack("unit")
	if err == nil {
		fmt.Println(string(result.Body))
	}
	// Output: []
}

func ExampleOAService_GetMemberDeviceStop() {
	service, _, _ := oaReadFixture("members/devices/unit/stops/1700000000", nil, 200, `{"data":{}}`)
	result, err := service.GetMemberDeviceStop("unit", "1700000000")
	if err == nil {
		fmt.Println(result.StatusCode)
	}
	// Output: 200
}
