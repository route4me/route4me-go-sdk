package vehicles_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/vehicles"
)

// This fixture accepts exactly one synthetic search request, without a network
// fallback. It verifies the full JSON body, including required zero values.
func newSearchFixture(baseURL, expectedBody, response string) (*vehicles.V5Service, *bulkFixture) {
	const key = "synthetic +&? key"
	var service *vehicles.V5Service
	if baseURL == "" {
		service = vehicles.NewV5Service(key)
		baseURL = "https://wh.route4me.com/modules"
	} else {
		service = vehicles.NewV5ServiceWithOptions(key, 9*time.Second, baseURL)
	}
	expected, err := url.Parse(baseURL)
	if err != nil {
		panic(err)
	}
	fixture := &bulkFixture{status: http.StatusOK, body: &bulkBody{Reader: strings.NewReader(response)}}
	service.Client.Client.Transport = bulkTransport(func(request *http.Request) (*http.Response, error) {
		fixture.calls++
		if fixture.calls != 1 || request.Method != http.MethodPost || request.URL.Scheme != expected.Scheme ||
			request.URL.Host != expected.Host || request.URL.EscapedPath() != expected.EscapedPath()+"/api/v5.0/vehicles/search" ||
			!reflect.DeepEqual(request.URL.Query(), url.Values{"api_key": {key}, "format": {"json"}}) ||
			request.Body == nil || request.Header.Get("Content-Type") != "application/json" {
			return nil, errors.New("unexpected vehicle search request")
		}
		defer request.Body.Close()
		body, err := io.ReadAll(request.Body)
		if err != nil {
			return nil, err
		}
		var got, want interface{}
		decoder := json.NewDecoder(strings.NewReader(string(body)))
		decoder.UseNumber()
		if err := decoder.Decode(&got); err != nil {
			return nil, err
		}
		if err := decoder.Decode(new(interface{})); err != io.EOF {
			return nil, errors.New("unexpected trailing search body")
		}
		decoder = json.NewDecoder(strings.NewReader(expectedBody))
		decoder.UseNumber()
		if err := decoder.Decode(&want); err != nil {
			return nil, err
		}
		if !reflect.DeepEqual(got, want) {
			return nil, errors.New("unexpected search fields")
		}
		if fixture.failure != nil {
			return nil, fixture.failure
		}
		return &http.Response{StatusCode: fixture.status, Body: fixture.body}, nil
	})
	return service, fixture
}

func TestV5VehiclesSearchRequests(t *testing.T) {
	for _, baseURL := range []string{"", "https://example.invalid/custom/modules"} {
		for _, tc := range []struct {
			name, body string
			query      vehicles.V5VehicleSearchQuery
		}{
			{"nil IDs", `{"vehicle_ids":[],"lat":0,"lng":0}`, vehicles.V5VehicleSearchQuery{}},
			{"empty IDs", `{"vehicle_ids":[],"lat":0,"lng":0}`, vehicles.V5VehicleSearchQuery{VehicleIDs: []string{}}},
			{"selected", `{"vehicle_ids":["van/1 ?#%+&","車","van/1 ?#%+&"],"lat":12.5,"lng":-34.75}`, vehicles.V5VehicleSearchQuery{VehicleIDs: []string{"van/1 ?#%+&", "車", "van/1 ?#%+&"}, Latitude: 12.5, Longitude: -34.75}},
		} {
			t.Run(baseURL+tc.name, func(t *testing.T) {
				service, fixture := newSearchFixture(baseURL, tc.body, `[]`)
				client, transport := service.Client.Client, service.Client.Client.Transport
				before, err := json.Marshal(tc.query)
				if err != nil {
					t.Fatal(err)
				}
				result, err := service.Search(&tc.query)
				if err != nil || result == nil || len(result) != 0 || fixture.calls != 1 || !fixture.body.closed {
					t.Fatalf("search request failed: %v", err)
				}
				after, err := json.Marshal(tc.query)
				if err != nil || string(before) != string(after) {
					t.Fatal("search input changed")
				}
				wantTimeout := 9 * time.Second
				if baseURL == "" {
					wantTimeout = route4me.DefaultTimeout
				}
				if service.Client.Client != client || reflect.ValueOf(client.Transport).Pointer() != reflect.ValueOf(transport).Pointer() || client.Timeout != wantTimeout {
					t.Fatal("configured client, transport or timeout changed")
				}
			})
		}
	}
}

func TestV5VehiclesSearchResponse(t *testing.T) {
	service, fixture := newSearchFixture("https://example.invalid", `{"vehicle_ids":["van-1","van-2"],"lat":0,"lng":0}`,
		`[{"vehicle_id":"van-2","member_id":9007199254740993,"vehicle_type_id":0,"is_operational":false,"vehicle_alias":"","external_telematics_vehicle_id":9223372036854775807,"vehicle_cost_new":0},{"vehicle_id":"van-1","member_id":null},{"vehicle_id":"van-2"}]`)
	result, err := service.Search(&vehicles.V5VehicleSearchQuery{VehicleIDs: []string{"van-1", "van-2"}})
	if err != nil || len(result) != 3 || fixture.calls != 1 || !fixture.body.closed {
		t.Fatalf("search response failed: %v", err)
	}
	first := result[0]
	if first.ID != "van-2" || result[1].ID != "van-1" || result[2].ID != "van-2" ||
		first.MemberID == nil || *first.MemberID != 9007199254740993 || first.TypeID == nil || *first.TypeID != 0 ||
		first.IsOperational == nil || *first.IsOperational || first.Alias == nil || *first.Alias != "" ||
		first.ExternalTelematicsVehicleID == nil || *first.ExternalTelematicsVehicleID != 9223372036854775807 ||
		first.CostNew == nil || *first.CostNew != 0 || result[1].MemberID != nil {
		t.Fatal("vehicle order, exact integers or optional values changed")
	}
	for _, payload := range []string{`[]`, `null`} {
		service, fixture = newSearchFixture("https://example.invalid", `{"vehicle_ids":[],"lat":0,"lng":0}`, payload)
		result, err = service.Search(&vehicles.V5VehicleSearchQuery{})
		if err != nil || len(result) != 0 || (result == nil) != (payload == `null`) || fixture.calls != 1 || !fixture.body.closed {
			t.Fatal("empty or null response changed")
		}
	}
}

func TestV5VehiclesSearchErrors(t *testing.T) {
	service, fixture := newSearchFixture("https://example.invalid", `{}`, `[]`)
	for _, query := range []*vehicles.V5VehicleSearchQuery{nil, {Latitude: math.NaN()}, {Longitude: math.Inf(1)}} {
		if result, err := service.Search(query); err == nil || result != nil || fixture.calls != 0 {
			t.Fatal("invalid search sent a request")
		}
	}
	for _, tc := range []struct {
		name, body string
		status     int
		readError  bool
	}{
		{"syntax", `[`, 200, false},
		{"trailing", `[] []`, 200, false},
		{"object", `{}`, 200, false},
		{"scalar", `true`, 200, false},
		{"partial", `[{"vehicle_id":"valid"},{"member_id":"invalid"}]`, 200, false},
		{"accepted", `{}`, 202, false},
		{"no content", "", 204, false},
		{"invalid", `{"error":"synthetic"}`, 406, false},
		{"server", "unavailable", 503, false},
		{"read", `[]`, 200, true},
		{"error read", `[]`, 406, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, fixture := newSearchFixture("https://example.invalid", `{"vehicle_ids":[],"lat":0,"lng":0}`, tc.body)
			fixture.status = tc.status
			if tc.readError {
				fixture.body.Reader = io.MultiReader(fixture.body.Reader, bulkReadError{})
			}
			result, err := service.Search(&vehicles.V5VehicleSearchQuery{})
			if err == nil || result != nil || fixture.calls != 1 || !fixture.body.closed {
				t.Fatal("expected one failed request and no partial result")
			}
			if tc.readError {
				if !errors.Is(err, io.ErrUnexpectedEOF) {
					t.Fatal("read error lost")
				}
			} else if tc.status != http.StatusOK {
				var httpError *vehicles.HTTPError
				if !errors.As(err, &httpError) || httpError.StatusCode != tc.status || string(httpError.Body) != tc.body || !errors.Is(err, route4me.InvalidStatusCode) {
					t.Fatal("HTTP error status or body lost")
				}
			}
		})
	}
	service, fixture = newSearchFixture("https://example.invalid", `{"vehicle_ids":[],"lat":0,"lng":0}`, `[]`)
	failure := errors.New("synthetic transport failure")
	fixture.failure = failure
	if result, err := service.Search(&vehicles.V5VehicleSearchQuery{}); result != nil || !errors.Is(err, failure) || fixture.calls != 1 {
		t.Fatal("transport error or request count changed")
	}
}

func ExampleV5Service_Search() {
	// The fixture installs a strict in-memory transport before any request.
	// For account requests, use vehicles.NewV5Service with the account API key.
	service, _ := newSearchFixture("https://example.invalid", `{"vehicle_ids":["van-1","van-2"],"lat":12.5,"lng":-34.75}`,
		`[{"vehicle_id":"van-2","vehicle_alias":"Delivery van"}]`)
	result, err := service.Search(&vehicles.V5VehicleSearchQuery{
		VehicleIDs: []string{"van-1", "van-2"}, Latitude: 12.5, Longitude: -34.75,
	})
	if err != nil {
		fmt.Println("Search failed:", err)
		return
	}
	for _, vehicle := range result {
		fmt.Println(vehicle.ID)
	}
	// Output: van-2
}
