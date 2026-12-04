package vehicles_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/vehicles"
)

type v5VehicleFixture struct {
	method, path, body, response string
	query                        url.Values
	status                       int
	transportErr                 error
	responseBody                 io.ReadCloser
	responseHeader               http.Header
	calls                        int
}

func (fixture *v5VehicleFixture) RoundTrip(request *http.Request) (*http.Response, error) {
	fixture.calls++
	if request.Body != nil {
		defer request.Body.Close()
	}
	if request.URL.Scheme != "https" || request.URL.Host != "example.invalid" ||
		request.Method != fixture.method || request.URL.EscapedPath() != fixture.path ||
		!reflect.DeepEqual(request.URL.Query(), fixture.query) {
		return nil, fmt.Errorf("unexpected v5 vehicle request")
	}
	var body []byte
	if request.Body != nil {
		var err error
		body, err = io.ReadAll(request.Body)
		if err != nil {
			return nil, err
		}
	}
	if fixture.body == "" {
		if len(body) != 0 {
			return nil, fmt.Errorf("unexpected vehicle body")
		}
	} else {
		if request.Header.Get("Content-Type") != "application/json" {
			return nil, fmt.Errorf("unexpected vehicle content type")
		}
		var got, want interface{}
		gotDecoder := json.NewDecoder(strings.NewReader(string(body)))
		gotDecoder.UseNumber()
		if err := gotDecoder.Decode(&got); err != nil {
			return nil, err
		}
		if err := gotDecoder.Decode(new(interface{})); err != io.EOF {
			return nil, fmt.Errorf("unexpected data after vehicle payload")
		}
		wantDecoder := json.NewDecoder(strings.NewReader(fixture.body))
		wantDecoder.UseNumber()
		if err := wantDecoder.Decode(&want); err != nil {
			return nil, err
		}
		if err := wantDecoder.Decode(new(interface{})); err != io.EOF {
			return nil, fmt.Errorf("invalid expected vehicle payload")
		}
		if !reflect.DeepEqual(got, want) {
			return nil, fmt.Errorf("unexpected vehicle payload")
		}
	}
	if fixture.transportErr != nil {
		return nil, fixture.transportErr
	}
	responseBody := fixture.responseBody
	if responseBody == nil {
		responseBody = io.NopCloser(strings.NewReader(fixture.response))
	}
	headers := fixture.responseHeader
	if headers == nil {
		headers = make(http.Header)
	}
	return &http.Response{StatusCode: fixture.status, Body: responseBody, Header: headers, Request: request}, nil
}

// The examples replace the HTTP transport with synthetic responses. For account
// requests, create the service with vehicles.NewV5Service(apiKey).
func newV5VehicleFixture(method, path string, query url.Values, body, response string) (*vehicles.V5Service, *v5VehicleFixture) {
	if query == nil {
		query = url.Values{}
	}
	query.Set("api_key", "example-key")
	query.Set("format", "json")
	fixture := &v5VehicleFixture{method: method, path: "/modules/api/v5.0/vehicles" + path, query: query, body: body, response: response, status: http.StatusOK}
	service := vehicles.NewV5ServiceWithOptions("example-key", route4me.DefaultTimeout, "https://example.invalid/modules")
	service.Client.Client.Transport = fixture
	return service, fixture
}

func ExampleV5Service_List() {
	service, _ := newV5VehicleFixture(http.MethodGet, "", url.Values{"show": []string{"active"}, "search_query": []string{"van"}}, "",
		`{"results":[{"vehicle_id":"van-1","vehicle_alias":"Delivery van"}]}`)
	items, err := service.List(&vehicles.V5VehicleQuery{Show: "active", SearchQuery: "van"})
	if err != nil {
		fmt.Println("Vehicle listing failed:", err)
		return
	}
	for _, vehicle := range items {
		fmt.Println(vehicle.ID)
	}
	// Output: van-1
}

func ExampleV5Service_Get() {
	service, _ := newV5VehicleFixture(http.MethodGet, "/van-1", nil, "", `{"vehicle_id":"van-1"}`)
	vehicle, err := service.Get("van-1")
	if err != nil {
		fmt.Println("Vehicle lookup failed:", err)
		return
	}
	fmt.Println("Vehicle:", vehicle.ID)
	// Output: Vehicle: van-1
}

func ExampleV5Service_Create() {
	service, _ := newV5VehicleFixture(http.MethodPost, "", nil,
		`{"vehicle_alias":"Delivery van","vehicle_model_year":2026}`, `{"vehicle_id":"van-1"}`)
	alias, year := "Delivery van", 2026
	vehicle, err := service.Create(&vehicles.V5Vehicle{Alias: &alias, ModelYear: &year})
	if err != nil {
		fmt.Println("Vehicle creation failed:", err)
		return
	}
	fmt.Println("Created vehicle:", vehicle.ID)
	// Output: Created vehicle: van-1
}

// Update explicitly supplies false; a nil IsOperational field would be omitted.
func ExampleV5Service_Update() {
	service, _ := newV5VehicleFixture(http.MethodPatch, "/van-1", nil,
		`{"is_operational":false}`, `{"vehicle_id":"van-1","is_operational":false}`)
	operational := false
	vehicle, err := service.Update("van-1", &vehicles.V5Vehicle{IsOperational: &operational})
	if err != nil {
		fmt.Println("Vehicle update failed:", err)
		return
	}
	fmt.Println("Updated vehicle:", vehicle.ID)
	// Output: Updated vehicle: van-1
}

func ExampleV5Service_Delete() {
	service, _ := newV5VehicleFixture(http.MethodDelete, "/van-1", nil, `{}`, `{"vehicle_id":"van-1","is_deleted":true}`)
	vehicle, err := service.Delete("van-1")
	if err != nil {
		fmt.Println("Vehicle deletion failed:", err)
		return
	}
	fmt.Println("Deleted vehicle:", vehicle.ID)
	// Output: Deleted vehicle: van-1
}

func ExampleV5Service_SyncPending() {
	service, _ := newV5VehicleFixture(http.MethodPost, "/sync/pending", nil,
		`{"vehicle_alias":"Van","r4m_telematics_gateway_connection_id":12,"r4m_telematics_gateway_vehicle_id":34}`, `{"vehicle_id":"van-1"}`)
	vehicle, err := service.SyncPending(&vehicles.PendingVehicle{Alias: "Van", GatewayConnectionID: 12, GatewayVehicleID: 34})
	if err != nil {
		fmt.Println("Vehicle sync failed:", err)
		return
	}
	fmt.Println(vehicle.ID)
	// Output: van-1
}
