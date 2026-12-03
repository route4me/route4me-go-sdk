package routing_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/routing"
)

type optimizationFixture struct {
	method       string
	path         string
	query        url.Values
	body         string
	response     string
	status       int
	transportErr error
	calls        int
}

func (fixture *optimizationFixture) RoundTrip(request *http.Request) (*http.Response, error) {
	fixture.calls++
	if request.Body != nil {
		defer request.Body.Close()
	}
	if fixture.transportErr != nil {
		return nil, fixture.transportErr
	}
	if request.Method != fixture.method || request.URL.Scheme != "https" ||
		request.URL.Host != "example.invalid" || request.URL.Path != fixture.path {
		return nil, fmt.Errorf("unexpected optimization request")
	}
	if !reflect.DeepEqual(request.URL.Query(), fixture.query) {
		return nil, fmt.Errorf("unexpected optimization query")
	}
	var data []byte
	if request.Body != nil {
		var err error
		data, err = io.ReadAll(request.Body)
		if err != nil {
			return nil, err
		}
	}
	if fixture.body == "" {
		if len(data) != 0 {
			return nil, fmt.Errorf("unexpected optimization request body")
		}
	} else {
		if request.Header.Get("Content-Type") != "application/json" {
			return nil, fmt.Errorf("unexpected optimization content type")
		}
		var got, want interface{}
		if err := json.Unmarshal(data, &got); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(fixture.body), &want); err != nil {
			return nil, err
		}
		if !reflect.DeepEqual(got, want) {
			return nil, fmt.Errorf("unexpected optimization payload: %s", data)
		}
	}
	return &http.Response{
		StatusCode: fixture.status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(fixture.response)),
		Request:    request,
	}, nil
}

// newOptimizationFixture uses a synthetic transport, so the examples require no
// credentials or provider requests. In an application, initialize Service.Client
// with route4me.NewClient(apiKey).
func newOptimizationFixture(method, path string, query url.Values, body, response string) (*routing.Service, *optimizationFixture) {
	if query == nil {
		query = url.Values{}
	}
	query.Set("api_key", "example-key")
	query.Set("format", "json")
	fixture := &optimizationFixture{
		method: method, path: path, query: query, body: body,
		response: response, status: http.StatusOK,
	}
	client := route4me.NewClientWithOptions("example-key", route4me.DefaultTimeout, "https://example.invalid")
	client.Client.Transport = fixture
	return &routing.Service{Client: client}, fixture
}

// Reoptimization is available through UpdateOptimization and its Reoptimize flag.
func ExampleService_UpdateOptimization_reoptimize() {
	service, _ := newOptimizationFixture(http.MethodPut, "/api.v4/optimization_problem.php",
		url.Values{"optimization_problem_id": []string{"demo-problem"}, "reoptimize": []string{"1"}},
		`{}`, `{"optimization_problem_id":"demo-problem"}`)

	optimization, err := service.UpdateOptimization(&routing.OptimizationParameters{
		ProblemID:  "demo-problem",
		Reoptimize: true,
	})
	if err != nil {
		fmt.Println("Reoptimization failed:", err)
		return
	}
	fmt.Println("Requested reoptimization:", optimization.ProblemID)

	// Output:
	// Requested reoptimization: demo-problem
}

// UpdateOptimization can submit an address linked to an existing order.
func ExampleService_UpdateOptimization_addOrder() {
	service, _ := newOptimizationFixture(http.MethodPut, "/api.v4/optimization_problem.php",
		url.Values{"optimization_problem_id": []string{"demo-problem"}},
		`{"addresses":[{"address":"101 Example Street","lat":40.7128,"lng":-74.0060,"order_id":101}]}`,
		`{"optimization_problem_id":"demo-problem","addresses":[{"order_id":101}]}`)

	optimization, err := service.UpdateOptimization(&routing.OptimizationParameters{
		ProblemID: "demo-problem",
		Addresses: []*routing.Address{{
			OrderID:       101,
			AddressString: "101 Example Street",
			Latitude:      40.7128,
			Longitude:     -74.0060,
		}},
	})
	if err != nil {
		fmt.Println("Order update failed:", err)
		return
	}
	for _, address := range optimization.Addresses {
		fmt.Printf("Optimization %s includes order %d\n", optimization.ProblemID, address.OrderID)
	}

	// Output:
	// Optimization demo-problem includes order 101
}

func ExampleService_GetHybridOptimization() {
	service, _ := newOptimizationFixture(http.MethodGet, "/api.v4/hybrid_date_optimization.php",
		url.Values{"target_date_string": []string{"2026-12-03"}, "timezone_offset_minutes": []string{"0"}},
		"", `{"optimization_problem_id":"hybrid-demo"}`)

	utcOffset := 0
	optimization, err := service.GetHybridOptimization(&routing.HybridOptimizationParameters{
		TargetDateString:       "2026-12-03",
		TimezoneOffsetMinutes: &utcOffset,
	})
	if err != nil {
		fmt.Println("Hybrid optimization lookup failed:", err)
		return
	}
	fmt.Println("Hybrid optimization:", optimization.ProblemID)

	// Output:
	// Hybrid optimization: hybrid-demo
}

func ExampleService_PredictOptimizationTime() {
	service, _ := newOptimizationFixture(http.MethodPost, "/api.v4/predict-optimization-time.php", nil,
		`{"parameters":{"route_name":"Example"},"addresses":[{"address":"Depot","is_depot":true,"lat":40.7128,"lng":-74.0060},{"address":"Stop","lat":40.7200,"lng":-74.0100}]}`,
		`{"time-prediction":[{"model":"matrix","value":3,"unit":"seconds"},{"model":"optimization","value":10,"unit":"seconds"}]}`)

	prediction, err := service.PredictOptimizationTime(&routing.OptimizationParameters{
		Parameters: &routing.RouteParameters{Name: "Example"},
		Addresses: []*routing.Address{
			{AddressString: "Depot", IsDepot: true, Latitude: 40.7128, Longitude: -74.0060},
			{AddressString: "Stop", Latitude: 40.7200, Longitude: -74.0100},
		},
	})
	if err != nil {
		fmt.Println("Prediction failed:", err)
		return
	}
	for _, stage := range prediction.TimePrediction {
		if stage.Value == nil {
			fmt.Printf("%s: estimate unavailable\n", stage.Model)
			continue
		}
		fmt.Printf("%s: %d %s\n", stage.Model, *stage.Value, stage.Unit)
	}

	// Output:
	// matrix: 3 seconds
	// optimization: 10 seconds
}

func ExampleService_UpdateOptimizationDestination() {
	service, _ := newOptimizationFixture(http.MethodPut, "/api.v4/optimization_problem.php",
		url.Values{
			"optimization_problem_id": []string{"demo-problem"},
			"route_destination_id":    []string{"7"},
			"route_id":                []string{"demo-route"},
		},
		`{"optimization_problem_id":"demo-problem","route_destination_id":7,"route_id":"demo-route","alias":"Updated stop"}`,
		`{"addresses":[{"route_destination_id":6,"alias":"Other stop"},{"route_destination_id":7,"alias":"Updated stop"}]}`)

	address, err := service.UpdateOptimizationDestination(&routing.Address{
		OptimizationProblemID: "demo-problem",
		RouteDestinationID:    json.Number("7"),
		RouteID:               "demo-route",
		Alias:                 "Updated stop",
	})
	if err != nil {
		fmt.Println("Destination update failed:", err)
		return
	}
	fmt.Printf("Destination %s: %s\n", address.RouteDestinationID, address.Alias)

	// Output:
	// Destination 7: Updated stop
}
