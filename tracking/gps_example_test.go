package tracking_test

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/routing"
	"github.com/route4me/route4me-go-sdk/tracking"
)

type gpsExampleTransport struct {
	timestamps []string
}

func (fixture *gpsExampleTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if len(fixture.timestamps) == 0 {
		return nil, fmt.Errorf("unexpected extra GPS request")
	}
	want := url.Values{
		"api_key": {"example-key"}, "format": {"json"}, "member_id": {"42"},
		"route_id": {"example-route"}, "lat": {"40.1250"}, "lng": {"-74.2500"},
		"course": {"90"}, "speed": {"12.5000"}, "device_type": {"android_phone"},
		"device_guid": {"sample/device +1"}, "device_timestamp": {fixture.timestamps[0]},
	}
	if r.Method != http.MethodGet || r.URL.Host != "example.invalid" || r.URL.Path != "/track/set.php" ||
		(r.Body != nil && r.Body != http.NoBody) || !reflect.DeepEqual(r.URL.Query(), want) {
		return nil, fmt.Errorf("unexpected GPS request")
	}
	fixture.timestamps = fixture.timestamps[1:]
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"status":true}`))}, nil
}

func gpsExampleService(timestamps ...string) *tracking.Service {
	client := route4me.NewClientWithOptions("example-key", route4me.DefaultTimeout, "https://example.invalid")
	client.Client.Transport = &gpsExampleTransport{timestamps: timestamps}
	return &tracking.Service{Client: client}
}

func ExampleService_SetGPS() {
	service := gpsExampleService("2026-01-15 12:00:00")
	position := &tracking.GPS{
		MemberID: 42, RouteID: "example-route", Latitude: 40.125, Longitude: -74.25,
		Course: 90, Speed: 12.5, DeviceType: routing.AndroidPhone,
		DeviceGUID: "sample/device +1", DeviceTimestamp: "2026-01-15 12:00:00",
	}
	acknowledgement, err := service.SetGPS(position)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(acknowledgement)
	// Output: {"status":true}
}

func ExampleService_SetGPS_track() {
	times := []string{"2026-01-15 12:00:00", "2026-01-15 12:01:00"}
	service := gpsExampleService(times...)
	point := tracking.GPS{
		MemberID: 42, RouteID: "example-route", Latitude: 40.125, Longitude: -74.25,
		Course: 90, Speed: 12.5, DeviceType: routing.AndroidPhone, DeviceGUID: "sample/device +1",
	}
	for _, timestamp := range times {
		point.DeviceTimestamp = timestamp
		acknowledgement, err := service.SetGPS(&point)
		if err != nil {
			fmt.Println(err)
			return
		}
		fmt.Println(timestamp, acknowledgement)
	}
	// Output:
	// 2026-01-15 12:00:00 {"status":true}
	// 2026-01-15 12:01:00 {"status":true}
}
