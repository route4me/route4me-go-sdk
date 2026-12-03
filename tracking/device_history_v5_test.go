package tracking_test

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/tracking"
)

type vehicleHistoryFixture struct {
	vehicleID string
	payload   []byte
	status    int
	calls     int
}

func (fixture *vehicleHistoryFixture) RoundTrip(r *http.Request) (*http.Response, error) {
	fixture.calls++
	want := url.Values{"api_key": {"example-key"}, "format": {"json"}, "vehicle_id": {fixture.vehicleID}}
	if r.Method != http.MethodGet || r.URL.Host != "wh.route4me.com" || r.URL.Path != "/modules/api/v5.0/gps" ||
		(r.Body != nil && r.Body != http.NoBody) || !reflect.DeepEqual(r.URL.Query(), want) {
		return nil, errors.New("unexpected vehicle history request")
	}
	return &http.Response{StatusCode: fixture.status, Body: io.NopCloser(bytes.NewReader(fixture.payload))}, nil
}

func TestDeviceTrackingHistoryV5(t *testing.T) {
	service := tracking.NewV5Service("example-key")
	fixture := &vehicleHistoryFixture{vehicleID: "van +&/one"}
	service.Client.Client.Transport = fixture
	if body, err := service.GetDeviceTrackingHistory(""); err == nil || body != nil || fixture.calls != 0 {
		t.Fatal("empty vehicle ID should fail before a request")
	}
	for _, tc := range []struct {
		status  int
		payload string
		err     error
	}{
		{http.StatusOK, "{\n  \"sample\": 9007199254740993\n}\n", nil},
		{http.StatusOK, "", nil},
		{http.StatusNotFound, "unavailable\n", route4me.InvalidStatusCode},
	} {
		fixture.status, fixture.payload = tc.status, []byte(tc.payload)
		body, err := service.GetDeviceTrackingHistory(fixture.vehicleID)
		if !errors.Is(err, tc.err) || !bytes.Equal(body, fixture.payload) {
			t.Fatalf("status %d: original bytes or error were lost", tc.status)
		}
	}
	if fixture.calls != 3 {
		t.Fatal("unexpected number of requests")
	}
}

func ExampleV5Service_GetDeviceTrackingHistory() {
	// A stand-in transport supplies a synthetic JSON document.
	service := tracking.NewV5Service("example-key")
	service.Client.Client.Transport = &vehicleHistoryFixture{vehicleID: "demo-van", status: http.StatusOK, payload: []byte("[]")}
	body, err := service.GetDeviceTrackingHistory("demo-van")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(string(body))
	// Output: []
}
