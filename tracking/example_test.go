package tracking_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/tracking"
)

// This example looks up an asset by tracking number. A local server supplies
// synthetic data so the example runs without credentials or provider requests.
func ExampleService_TrackAssets() {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api.v4/status.php" ||
			r.URL.Query().Get("tracking") != "DEMO-ASSET" {
			http.Error(w, "unexpected asset lookup", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{
			"tracking_number": "DEMO-ASSET",
			"delivered": false,
			"locations": [{"lat": 40.7128, "lng": -74.0060}]
		}`)
	}))
	defer server.Close()

	// For the Route4Me API, create the client with route4me.NewClient(apiKey).
	client := route4me.NewClientWithOptions("example-key", route4me.DefaultTimeout, server.URL)
	client.Client = server.Client()
	service := &tracking.Service{Client: client}
	asset, err := service.TrackAssets("DEMO-ASSET")
	if err != nil {
		fmt.Println("Asset lookup failed:", err)
		return
	}

	fmt.Println("Tracking number:", asset.TrackingNumber)
	fmt.Println("Delivered:", asset.Delivered)
	if len(asset.Locations) == 0 {
		fmt.Println("No locations reported")
		return
	}
	location := asset.Locations[0]
	fmt.Printf("Location: %.4f, %.4f\n", location.Lat, location.Lng)

	// Output:
	// Tracking number: DEMO-ASSET
	// Delivered: false
	// Location: 40.7128, -74.0060
}
