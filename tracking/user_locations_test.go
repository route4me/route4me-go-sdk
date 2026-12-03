package tracking_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/tracking"
)

func userLocationFixture(query string, status int, body string) (*tracking.Service, func()) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		values := r.URL.Query()
		if r.Method != http.MethodGet || r.URL.Path != "/api/track/view_user_locations.php" ||
			values.Get("query") != query || (len(values["query"]) > 0) != (query != "") {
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
