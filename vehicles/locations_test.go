package vehicles_test

import (
	"fmt"
	"io/ioutil"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/vehicles"
)

func ExampleV5Service_GetLocations() {
	service := vehicles.NewV5Service("example-key")
	service.Client.Client.Transport = exampleTransport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       ioutil.NopCloser(strings.NewReader(`{"data":[{"vehicle_id":"van-1","activity_timestamp":1730000000,"lat":38.25,"lng":-121.5}]}`)),
		}, nil
	})
	locations, err := service.GetLocations("van-1")
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, location := range locations {
		fmt.Println(location.VehicleID, location.ActivityTimestamp, location.Latitude, location.Longitude)
	}
	// Output: van-1 1730000000 38.25 -121.5
}

func TestV5VehicleLocations(t *testing.T) {
	for _, tc := range []struct {
		name    string
		ids     []string
		status  int
		body    string
		wantErr bool
	}{
		{"no filter", nil, http.StatusOK, `{"data":[]}`, false},
		{"repeated IDs", []string{"a/b", "c+d & e", "a/b"}, http.StatusOK, `{"data":[]}`, false},
		{"invalid filter", []string{"invalid"}, http.StatusNotAcceptable, `{"errors":["invalid vehicle"]}`, true},
		{"invalid JSON", nil, http.StatusOK, `{"data":[`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := vehicles.NewV5ServiceWithOptions("example-key", time.Second, "https://example.invalid/modules")
			service.Client.Client.Transport = exampleTransport(func(r *http.Request) (*http.Response, error) {
				query := r.URL.Query()
				if r.Method != http.MethodGet || r.URL.Host != "example.invalid" || r.URL.Path != "/modules/api/v5.0/vehicles/location" {
					t.Fatalf("unexpected request: %s %s %s", r.Method, r.URL.Host, r.URL.Path)
				}
				if !reflect.DeepEqual(query["ids[]"], tc.ids) || query.Get("api_key") != "example-key" || query.Get("format") != "json" {
					t.Fatal("unexpected vehicle location query")
				}
				return &http.Response{StatusCode: tc.status, Body: ioutil.NopCloser(strings.NewReader(tc.body))}, nil
			})
			got, err := service.GetLocations(tc.ids...)
			if (err != nil) != tc.wantErr {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.wantErr && got != nil {
				t.Fatalf("unexpected results after error: %v", got)
			}
			if !tc.wantErr && (got == nil || len(got) != 0) {
				t.Fatalf("expected an empty location list, got %#v", got)
			}
		})
	}
	service := vehicles.NewV5Service("example-key")
	if service.Client.BaseURL != "https://wh.route4me.com/modules" || service.Client.Client.Timeout != route4me.DefaultTimeout {
		t.Fatal("unexpected v5 service defaults")
	}
}
