package routing

import (
	"io/ioutil"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/route4me/route4me-go-sdk"
)

type formTransport func(*http.Request) (*http.Response, error)

func (f formTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestRoutingFormSerialization(t *testing.T) {
	for _, tc := range []struct {
		name string
		path string
		form url.Values
		call func(*Service) error
	}{
		{
			name: "merge", path: mergeRoutesEndpoint,
			form: url.Values{
				"route_ids": {"route-a,route-b"}, "depot_address": {"North depot"},
				"remove_origin": {"1"}, "depot_lat": {"40.1250"}, "depot_lng": {"-73.5000"},
			},
			call: func(s *Service) error {
				return s.MergeRoutes(&MergeRequest{
					RouteIDs: "route-a,route-b", DepotAddress: "North depot", RemoveOrigin: true,
					DepotLatitude: 40.125, DepotLongitude: -73.5,
				})
			},
		},
		{
			name: "share", path: shareRouteEndpoint,
			form: url.Values{"recipient_email": {"recipient@example.invalid"}},
			call: func(s *Service) error {
				return s.ShareRoute("route-a", "recipient@example.invalid")
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := route4me.NewClientWithOptions("test-key", route4me.DefaultTimeout, "https://example.invalid")
			calls := 0
			client.Client.Transport = formTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.Method != http.MethodPost || r.URL.Path != tc.path {
					t.Fatalf("request = %s %s", r.Method, r.URL.Path)
				}
				if err := r.ParseMultipartForm(1024); err != nil {
					t.Fatal(err)
				}
				defer r.MultipartForm.RemoveAll()
				if got := url.Values(r.MultipartForm.Value); !reflect.DeepEqual(got, tc.form) {
					t.Errorf("form = %v, want %v", got, tc.form)
				}
				if tc.name == "share" {
					query := r.URL.Query()
					if query.Get("route_id") != "route-a" || query.Get("response_format") != "json" {
						t.Errorf("share query = %v", query)
					}
				}
				return &http.Response{StatusCode: http.StatusOK, Body: ioutil.NopCloser(strings.NewReader(`{"status":true}`))}, nil
			})
			if err := tc.call(&Service{Client: client}); err != nil {
				t.Fatal(err)
			}
			if calls != 1 {
				t.Fatalf("requests = %d, want 1", calls)
			}
		})
	}
}
