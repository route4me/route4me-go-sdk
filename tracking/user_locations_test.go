package tracking_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/tracking"
)

func userLocationFixture(query string, status int, body string) (*tracking.Service, func()) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		want := url.Values{"api_key": {"test-key"}, "format": {"json"}}
		if query != "" {
			want.Set("query", query)
		}
		if r.Method != http.MethodGet || r.URL.Path != "/api/track/view_user_locations.php" ||
			!reflect.DeepEqual(r.URL.Query(), want) {
			http.Error(w, "unexpected lookup", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		fmt.Fprint(w, body)
	}))
	client := route4me.NewClientWithOptions("test-key", route4me.DefaultTimeout, server.URL)
	client.Client = server.Client()
	return &tracking.Service{Client: client}, server.Close
}

func ExampleService_GetUserLocations() {
	service, closeServer := userLocationFixture("", http.StatusOK,
		`{"2":{"member_data":{"member_id":2},"tracking":[]},"1":{"member_data":{"member_id":1},"tracking":{"position_lat":40.1,"position_lng":-73.9}}}`)
	defer closeServer()
	locations, err := service.GetUserLocations()
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, location := range locations {
		fmt.Printf("Member %s: %d position(s)\n", location.Member.ID, len(location.Tracking))
	}
	// Output:
	// Member 1: 1 position(s)
	// Member 2: 0 position(s)
}

func ExampleService_SearchUserLocations() {
	service, closeServer := userLocationFixture("North & West", http.StatusOK,
		`[{"member_data":{"member_id":"42","member_first_name":"North"},"tracking":{"position_lat":40.1,"position_lng":-73.9}}]`)
	defer closeServer()
	locations, err := service.SearchUserLocations("North & West")
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, location := range locations {
		for _, p := range location.Tracking {
			fmt.Println(location.Member.FirstName, p.Latitude, p.Longitude)
		}
	}
	// Output: North 40.1 -73.9
}

func TestUserLocationResponses(t *testing.T) {
	t.Run("keyed records", testKeyedUserLocationResponses)
	for _, tc := range []struct {
		name   string
		status int
		body   string
		failed bool
	}{
		{"empty array", 200, "[]", false},
		{"empty object", 200, "{}", false},
		{"invalid position", 200, `[{"tracking":"bad position"}]`, true},
		{"unexpected response", 200, `"bad response"`, true},
		{"API failure", 503, `{"errors":["unavailable"]}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, closeServer := userLocationFixture("", tc.status, tc.body)
			defer closeServer()
			results, err := service.GetUserLocations()
			if (err != nil) != tc.failed || len(results) != 0 {
				t.Fatalf("GetUserLocations() = %v, %v", results, err)
			}
		})
	}
}

func testKeyedUserLocationResponses(t *testing.T) {
	const id = "9007199254740993"
	full := tracking.UserLocation{
		Member: tracking.LocationMember{ID: id, FirstName: "North", LastName: "West", Email: "member@example.invalid"},
		Tracking: tracking.UserPositions{{
			RouteID: "route-1", DeviceID: "device-1", Latitude: 12.5, Longitude: -6.25, ActivityTimestamp: id,
		}},
		FromCache: true,
	}
	for _, tc := range []struct {
		name string
		body string
		want []tracking.UserLocation
	}{
		{"null", "null", nil},
		{"empty object", "{}", []tracking.UserLocation{}},
		{"empty array", "[]", []tracking.UserLocation{}},
		{"one record", `{"key":{"member_data":{"member_id":9007199254740993,"member_first_name":"North","member_last_name":"West","member_email":"member@example.invalid"},"tracking":{"route_id":"route-1","device_id":"device-1","position_lat":12.5,"position_lng":-6.25,"activity_timestamp":"9007199254740993"},"from_cache":true}}`, []tracking.UserLocation{full}},
		{"empty tracking", `{"key":{"tracking":[]}}`, []tracking.UserLocation{{Tracking: tracking.UserPositions{}}}},
		{"duplicate key", `{"key":{"from_cache":true},"key":{"tracking":null}}`, []tracking.UserLocation{{}}},
		{"lexical order", `{"2":{"member_data":{"member_id":2}},"10":{"member_data":{"member_id":"10"}}}`, []tracking.UserLocation{{Member: tracking.LocationMember{ID: "10"}}, {Member: tracking.LocationMember{ID: "2"}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, closeServer := userLocationFixture("A & B", http.StatusOK, tc.body)
			defer closeServer()
			locations, err := service.SearchUserLocations("A & B")
			if err != nil || !reflect.DeepEqual(locations, tc.want) {
				t.Fatalf("locations = %+v, err = %v, want %+v", locations, err, tc.want)
			}
			if tc.name == "one record" {
				locations[0].Tracking[0].DeviceID = "changed"
				again, err := service.SearchUserLocations("A & B")
				if err != nil || !reflect.DeepEqual(again, tc.want) {
					t.Fatalf("second lookup = %+v, err = %v", again, err)
				}
			}
		})
	}
	service, closeServer := userLocationFixture("", http.StatusOK, `{"key":{"from_cache":[]}}`)
	defer closeServer()
	locations, err := service.GetUserLocations()
	var typeErr *json.UnmarshalTypeError
	if locations != nil || !errors.As(err, &typeErr) {
		t.Fatalf("invalid keyed record = %+v, err = %v", locations, err)
	}
}
