package telematics

import (
	"io/ioutil"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"
)

type vendorRequestTransport func(*http.Request) (*http.Response, error)

func (transport vendorRequestTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

func vendorRequestService(t *testing.T, want url.Values, body string) (*TelematicsService, *int) {
	t.Helper()
	requests := 0
	want.Set("api_key", "example-key")
	want.Set("format", "json")
	service := NewTelematicsServiceWithOptions("example-key", time.Second, "https://example.invalid")
	service.client.Client.Transport = vendorRequestTransport(func(request *http.Request) (*http.Response, error) {
		requests++
		if request.Method != http.MethodGet || request.URL.Path != vendorsEndpoint {
			t.Errorf("unexpected request: %s %s", request.Method, request.URL.Path)
		}
		if got := request.URL.Query(); !reflect.DeepEqual(got, want) {
			t.Errorf("query = %v, want %v", got, want)
		}
		if request.Body != nil && request.Body != http.NoBody {
			t.Error("GET request unexpectedly has a body")
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       ioutil.NopCloser(strings.NewReader(body)),
			Request:    request,
		}, nil
	})
	return service, &requests
}

func TestVendorSearchQuery(t *testing.T) {
	for _, tc := range []struct {
		name  string
		query VendorQuery
		want  url.Values
	}{
		{"keyword", VendorQuery{Search: "North & South"}, url.Values{"s": {"North & South"}}},
		{"feature", VendorQuery{Feature: "Satellite"}, url.Values{"feature": {"Satellite"}}},
		{"size", VendorQuery{Size: VendorSizeRegional}, url.Values{"size": {"regional"}}},
		{"country", VendorQuery{Country: "GB"}, url.Values{"country": {"GB"}}},
		{"integrated", VendorQuery{Integrated: true}, url.Values{"is_integrated": {"1"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, requests := vendorRequestService(t, tc.want, `{"vendors":[{"id":"17","name":"North Fleet"}]}`)
			vendors, err := service.SearchVendors(&tc.query)
			if err != nil || len(vendors) != 1 || vendors[0].ID != "17" || vendors[0].Name != "North Fleet" {
				t.Fatalf("SearchVendors returned %v, %v", vendors, err)
			}
			if *requests != 1 {
				t.Fatalf("sent %d requests, want 1", *requests)
			}
		})
	}
}

func TestVendorComparisonQuery(t *testing.T) {
	for _, tc := range []struct {
		name string
		ids  []int
		want url.Values
	}{
		{"multiple", []int{17, 23, 17}, url.Values{"vendors": {"17,23,17"}}},
		{"single", []int{17}, url.Values{"vendors": {"17"}}},
		{"empty", nil, url.Values{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, requests := vendorRequestService(t, tc.want, `{"vendors":[{"id":"17"},{"id":"23"}]}`)
			vendors, err := service.CompareVendors(tc.ids...)
			if err != nil || len(vendors) != 2 || vendors[0].ID != "17" || vendors[1].ID != "23" {
				t.Fatalf("CompareVendors returned %v, %v", vendors, err)
			}
			if *requests != 1 {
				t.Fatalf("sent %d requests, want 1", *requests)
			}
		})
	}
}
