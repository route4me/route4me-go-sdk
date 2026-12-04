package telematics_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/telematics"
)

var gatewayInfoOperations = []struct {
	name string
	path func(string) string
	call func(*telematics.GatewayService, string) (*telematics.GatewayResponse, error)
}{
	{"vehicle", func(id string) string { return "/api/info/vehicle/" + id }, (*telematics.GatewayService).GetVehicleInfo},
	{"tracking", func(id string) string { return "/api/info/vehicle/" + id + "/track" }, (*telematics.GatewayService).GetVehicleTracking},
	{"vehicles", func(string) string { return "/api/info/vehicles" }, func(s *telematics.GatewayService, _ string) (*telematics.GatewayResponse, error) {
		return s.GetVehiclesInfo()
	}},
}

func newGatewayInfoFixture(baseURL, path, response string, status int) (*telematics.GatewayService, *gatewayVehicleFixture) {
	service, fixture := newGatewayVehicleFixture(baseURL, path, response, status)
	fixture.accept = "application/json, text/html;q=0.9"
	return service, fixture
}

func TestGatewayInfoRequests(t *testing.T) {
	for _, operation := range gatewayInfoOperations {
		for _, baseURL := range []string{"", "https://example.invalid/prefix"} {
			for _, tc := range []struct{ id, escaped string }{
				{"9007199254740993", "9007199254740993"},
				{"a/b ?#%+", "a%2Fb%20%3F%23%25+"},
				{"%2F", "%252F"},
			} {
				t.Run(operation.name+baseURL+tc.escaped, func(t *testing.T) {
					service, fixture := newGatewayInfoFixture(baseURL, operation.path(tc.escaped), `{}`, 200)
					client := service.Client
					redirects := 0
					client.CheckRedirect = func(*http.Request, []*http.Request) error { redirects++; return nil }
					policy := reflect.ValueOf(client.CheckRedirect).Pointer()
					result, err := operation.call(service, tc.id)
					if err != nil || result == nil || result.StatusCode != 200 || string(result.Body) != `{}` || fixture.calls != 1 || !fixture.body.closed {
						t.Fatal("gateway info request or closure changed")
					}
					wantTimeout := 11 * time.Second
					if baseURL == "" {
						wantTimeout = route4me.DefaultTimeout
					}
					if service.Client != client || client.Transport != fixture || client.Timeout != wantTimeout || reflect.ValueOf(client.CheckRedirect).Pointer() != policy || redirects != 0 {
						t.Fatal("configured info client changed")
					}
				})
			}
		}
	}
}

func TestGatewayInfoResponses(t *testing.T) {
	responses := []string{
		`{"member_id":9007199254740993,"vehicle_id":"synthetic-vehicle","vehicle_alias":17,"vehicle_make":null,"latitude":0.1234567890123456789,"longitude":0,"last_moved_at":1767225600,"last_position_received":"synthetic-time","custom_data":{"future":false},"vin_data":{"unknown":null}}`,
		`[{"timestamp":9007199254740993,"latitude":0,"longitude":-0.1234567890123456789,"speed":0},{"timestamp":"9007199254740995","latitude":1,"longitude":2,"speed":3,"future":true}]`,
		`[{"vehicle_id":"second","vehicle_alias":17,"last_moved_at":0},{"vehicle_id":"first","vehicle_alias":"provider-alias","custom_data":{"exact":9007199254740993}}]`,
	}
	for index, operation := range gatewayInfoOperations {
		for _, response := range []string{responses[index], `{}`, `[]`, `null`, "", "<html>synthetic response</html>", "\x00opaque\xff"} {
			service, fixture := newGatewayInfoFixture("https://example.invalid", operation.path("synthetic"), response, 200)
			fixture.header.Set("Content-Type", "text/html")
			result, err := operation.call(service, "synthetic")
			if err != nil || result == nil || string(result.Body) != response || result.Header.Get("Content-Type") != "text/html" || fixture.calls != 1 || !fixture.body.closed {
				t.Fatal("gateway info bytes, media type or closure changed")
			}
			fixture.header["X-Synthetic"][0] = "changed"
			if !reflect.DeepEqual(result.Header.Values("X-Synthetic"), []string{"first", "second"}) {
				t.Fatal("info headers share transport storage")
			}
			result.Header.Set("Other", "changed")
			if fixture.header.Get("Other") != "" {
				t.Fatal("info result modified transport headers")
			}
		}
	}
}

func TestGatewayInfoErrors(t *testing.T) {
	for _, operation := range gatewayInfoOperations {
		for _, status := range []int{200, 202, 204, 302, 307, 308, 403, 500} {
			service, fixture := newGatewayInfoFixture("https://example.invalid", operation.path("synthetic"), "opaque", status)
			fixture.header.Set("Location", "https://elsewhere.invalid/do-not-follow")
			redirects := 0
			service.Client.CheckRedirect = func(*http.Request, []*http.Request) error { redirects++; return nil }
			result, err := operation.call(service, "synthetic")
			if result == nil || result.StatusCode != status || string(result.Body) != "opaque" || result.Header.Get("Location") != "https://elsewhere.invalid/do-not-follow" || fixture.calls != 1 || !fixture.body.closed || redirects != 0 {
				t.Fatal("info HTTP reply lost or redirect followed")
			}
			if status >= 200 && status < 300 {
				if err != nil {
					t.Fatal("successful raw info response rejected")
				}
			} else {
				var statusError *telematics.HTTPError
				if !errors.Is(err, route4me.InvalidStatusCode) || !errors.As(err, &statusError) || statusError.StatusCode != status || string(statusError.Body) != "opaque" || strings.Contains(err.Error(), "opaque") {
					t.Fatal("info HTTP error details changed")
				}
			}
		}
		for _, status := range []int{200, 500} {
			service, fixture := newGatewayInfoFixture("https://example.invalid", operation.path("synthetic"), "partial", status)
			cause := errors.New("synthetic read detail")
			fixture.body.Reader = io.MultiReader(fixture.body.Reader, gatewayVehicleReadFailure{cause})
			result, err := operation.call(service, "synthetic")
			if result == nil || result.StatusCode != status || string(result.Body) != "partial" || !errors.Is(err, cause) || errors.Is(err, route4me.InvalidStatusCode) || strings.Contains(err.Error(), "synthetic") || !fixture.body.closed || fixture.calls != 1 {
				t.Fatal("info partial read or error precedence changed")
			}
		}
		for _, cause := range []error{context.Canceled, context.DeadlineExceeded, errors.New("synthetic transport detail")} {
			service, fixture := newGatewayInfoFixture("https://example.invalid", operation.path("synthetic"), "", 200)
			fixture.err = cause
			result, err := operation.call(service, "synthetic")
			if result != nil || !errors.Is(err, cause) || fixture.calls != 1 || strings.Contains(err.Error(), "api_token") || strings.Contains(err.Error(), "synthetic") || strings.Contains(err.Error(), "example.invalid") {
				t.Fatal("info transport cause lost or request details rendered")
			}
		}
	}
}

func TestGatewayInfoInvalidInput(t *testing.T) {
	for _, operation := range gatewayInfoOperations {
		service := telematics.NewGatewayService("")
		fixture := &gatewayVehicleFixture{}
		service.Client.Transport = fixture
		if result, err := operation.call(service, "synthetic"); err == nil || result != nil || fixture.calls != 0 {
			t.Fatal("missing info API token reached transport")
		}
		if operation.name != "vehicles" {
			service = telematics.NewGatewayService("synthetic-token")
			service.Client.Transport = fixture
			for _, id := range []string{"", ".", ".."} {
				if result, err := operation.call(service, id); err == nil || result != nil || fixture.calls != 0 {
					t.Fatal("invalid vehicle ID reached transport")
				}
			}
		}
		service = telematics.NewGatewayServiceWithOptions("synthetic-token", time.Second, "https://%synthetic-private")
		service.Client.Transport = fixture
		if result, err := operation.call(service, "synthetic"); err == nil || result != nil || fixture.calls != 0 || strings.Contains(err.Error(), "synthetic") {
			t.Fatal("invalid info URL accepted or rendered")
		}
	}
}

func ExampleGatewayService_GetVehicleInfo() {
	// The helper constructs NewGatewayService and installs a strict offline
	// transport. A real caller supplies its existing gateway API token instead.
	service, _ := newGatewayInfoFixture("", "/api/info/vehicle/synthetic-vehicle", `{"vehicle_id":"synthetic-vehicle","vehicle_alias":17}`, 200)
	result, err := service.GetVehicleInfo("synthetic-vehicle")
	if err != nil {
		fmt.Println("Vehicle info failed:", err)
		return
	}
	var vehicle struct {
		ID string `json:"vehicle_id"`
	}
	if err := json.Unmarshal(result.Body, &vehicle); err != nil {
		fmt.Println("Decode vehicle info failed:", err)
		return
	}
	fmt.Println(vehicle.ID)
	// Output: synthetic-vehicle
}

func ExampleGatewayService_GetVehicleTracking() {
	service, _ := newGatewayInfoFixture("", "/api/info/vehicle/synthetic-vehicle/track", `[{"timestamp":1767225600,"latitude":0,"longitude":0,"speed":0}]`, 200)
	result, err := service.GetVehicleTracking("synthetic-vehicle")
	if err != nil {
		fmt.Println("Vehicle tracking failed:", err)
		return
	}
	var points []struct {
		Timestamp json.Number `json:"timestamp"`
	}
	if err := json.Unmarshal(result.Body, &points); err != nil {
		fmt.Println("Decode tracking failed:", err)
		return
	}
	if len(points) == 0 {
		fmt.Println("No tracking points")
		return
	}
	fmt.Printf("%d point at %s\n", len(points), points[0].Timestamp)
	// Output: 1 point at 1767225600
}

func ExampleGatewayService_GetVehiclesInfo() {
	service, _ := newGatewayInfoFixture("", "/api/info/vehicles", `[{"vehicle_id":"synthetic-a"},{"vehicle_id":"synthetic-b"}]`, 200)
	result, err := service.GetVehiclesInfo()
	if err != nil {
		fmt.Println("Vehicles info failed:", err)
		return
	}
	var vehicles []struct {
		ID string `json:"vehicle_id"`
	}
	if err := json.Unmarshal(result.Body, &vehicles); err != nil {
		fmt.Println("Decode vehicles info failed:", err)
		return
	}
	fmt.Printf("%d vehicles\n", len(vehicles))
	// Output: 2 vehicles
}
