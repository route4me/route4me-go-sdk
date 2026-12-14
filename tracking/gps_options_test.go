package tracking_test

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/routing"
	"github.com/route4me/route4me-go-sdk/tracking"
)

type gpsOptionsTransport struct {
	query  url.Values
	status int
	body   string
	calls  int
}

func (f *gpsOptionsTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	f.calls++
	if r.Method != http.MethodGet || r.URL.Host != "example.invalid" || r.URL.Path != "/track/set.php" ||
		r.Body != http.NoBody || r.ContentLength != 0 || !reflect.DeepEqual(r.URL.Query(), f.query) {
		return nil, errors.New("unexpected GPS request")
	}
	return &http.Response{StatusCode: f.status, Body: io.NopCloser(strings.NewReader(f.body))}, nil
}

func TestSetGPSWithOptions(t *testing.T) {
	const timestamp = "2026-01-15 12:00:00"
	member, vehicle, north := 42, 7, 0
	zero, longitude := 0.0, -74.25
	point := tracking.GPSOptions{
		MemberID: &member, RouteID: "route +/a", VehicleID: &vehicle, TxID: "tx-1",
		Course: &north, Speed: &zero, Latitude: &zero, Longitude: &longitude, Altitude: &zero,
		DeviceType: routing.AndroidPhone, DeviceGUID: "sample/device +1", DeviceTimestamp: timestamp, AppVersion: "1.2",
	}
	fixture := &gpsOptionsTransport{
		status: http.StatusOK, body: " acknowledgment\n",
		query: url.Values{
			"api_key": {"example-key"}, "format": {"json"}, "route_id": {"route +/a"},
			"member_id": {"42"}, "vehicle_id": {"7"}, "tx_id": {"tx-1"},
			"course": {"0"}, "speed": {"0.0000"}, "lat": {"0.0000"}, "lng": {"-74.2500"}, "altitude": {"0.0000"},
			"device_type": {"android_phone"}, "device_guid": {"sample/device +1"}, "device_timestamp": {timestamp}, "app_version": {"1.2"},
		},
	}
	client := route4me.NewClientWithOptions("example-key", route4me.DefaultTimeout, "https://example.invalid")
	client.Client.Transport = fixture
	service := &tracking.Service{Client: client}
	if got, err := service.SetGPSWithOptions(point); err != nil || got != fixture.body || fixture.calls != 1 {
		t.Fatalf("explicit values: body = %q, calls = %d, error = %v", got, fixture.calls, err)
	}

	point.Course, point.Speed, point.Altitude = nil, nil, nil
	fixture.query.Del("course")
	fixture.query.Del("speed")
	fixture.query.Del("altitude")
	fixture.status, fixture.body = http.StatusServiceUnavailable, "<p>Unavailable</p>"
	if got, err := service.SetGPSWithOptions(point); err != route4me.InvalidStatusCode || got != fixture.body || fixture.calls != 2 {
		t.Fatalf("omitted values: body = %q, calls = %d, error = %v", got, fixture.calls, err)
	}

	fixture.query.Del("lat")
	legacy := &tracking.GPS{
		MemberID: member, RouteID: point.RouteID, VehicleID: vehicle, TxID: point.TxID, Longitude: longitude,
		DeviceType: point.DeviceType, DeviceGUID: point.DeviceGUID, DeviceTimestamp: timestamp, AppVersion: point.AppVersion,
	}
	if got, err := service.SetGPS(legacy); err != route4me.InvalidStatusCode || got != fixture.body || fixture.calls != 3 {
		t.Fatalf("legacy values: body = %q, calls = %d, error = %v", got, fixture.calls, err)
	}
}
