package vehicles_test

import (
	"fmt"
	"io/ioutil"
	"net/http"
	"strings"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/vehicles"
)

type exampleTransport func(*http.Request) (*http.Response, error)

func (f exampleTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func ExampleService_GetVehicles() {
	// Use a synthetic response so the example runs without an account or network.
	// For an account request, use route4me.NewClient with your own API key.
	client := route4me.NewClientWithOptions("example-key", route4me.DefaultTimeout, "https://example.invalid")
	client.Client.Transport = exampleTransport(func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/vehicles/view_vehicles.php" {
			return nil, fmt.Errorf("unexpected vehicle request")
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       ioutil.NopCloser(strings.NewReader(`[{"vehicle_id":"vehicle-1","vehicle_alias":"Delivery van"}]`)),
		}, nil
	})
	service := &vehicles.Service{Client: client}
	items, err := service.GetVehicles()
	if err != nil {
		fmt.Println("Could not list vehicles:", err)
		return
	}
	for _, vehicle := range items {
		fmt.Println(vehicle.ID, vehicle.Alias)
	}
	// Output: vehicle-1 Delivery van
}
