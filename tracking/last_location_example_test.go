package tracking_test

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/tracking"
)

type lastLocationTransport struct{}

func (lastLocationTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	want := url.Values{"api_key": {"example-key"}, "format": {"json"}, "route_id": {"route-one"}, "device_tracking_history": {"1"}}
	if r.Method != http.MethodGet || r.URL.Scheme != "https" || r.URL.Host != "example.invalid" || r.URL.Path != "/api.v4/route.php" ||
		!reflect.DeepEqual(r.URL.Query(), want) || (r.Body != nil && r.Body != http.NoBody) {
		return nil, errors.New("unexpected route history request")
	}
	body := `{"tracking_history":[{"lt":"40.25","lg":"-73.75","s":"12.5","ts":"1700000100"}]}`
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func ExampleService_GetLastLocation() {
	client := route4me.NewClientWithOptions("example-key", route4me.DefaultTimeout, "https://example.invalid")
	client.Client.Transport = lastLocationTransport{}
	service := tracking.Service{Client: client}
	route, err := service.GetLastLocation("route-one")
	if err != nil {
		panic(err)
	}
	for _, point := range route.TrackingHistory {
		fmt.Println(point.Timestamp, point.Latitude, point.Longitude)
	}
	// Output: 1700000100 40.25 -73.75
}
