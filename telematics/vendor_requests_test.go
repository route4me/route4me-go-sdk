package telematics

import (
	"errors"
	"io/ioutil"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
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
		if request.Method != http.MethodGet || request.URL.Scheme != "https" || request.URL.Host != "example.invalid" || request.URL.Path != vendorsEndpoint {
			t.Errorf("unexpected request: %s %s", request.Method, request.URL.Path)
		}
		if got := request.URL.Query(); !reflect.DeepEqual(got, want) {
			t.Errorf("query = %v, want %v", got, want)
		}
		if request.Body != nil && request.Body != http.NoBody {
			t.Error("GET request unexpectedly has a body")
		}
		if request.ContentLength != 0 || request.Header.Get("Content-Type") != "" {
			t.Error("GET request unexpectedly has body metadata")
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
	maxInt := int(^uint(0) >> 1)
	minInt := -maxInt - 1
	maxText, minText := "2147483647", "-2147483648"
	if strconv.IntSize == 64 {
		maxText, minText = "9223372036854775807", "-9223372036854775808"
	}
	for _, tc := range []struct {
		name string
		ids  []int
		want url.Values
	}{
		{"multiple", []int{17, 23, 17}, url.Values{"vendors": {"17,23,17"}}},
		{"single", []int{17}, url.Values{"vendors": {"17"}}},
		{"zero", []int{0}, url.Values{"vendors": {"0"}}},
		{"negative", []int{-1000}, url.Values{"vendors": {"-1000"}}},
		{"minimum", []int{minInt}, url.Values{"vendors": {minText}}},
		{"maximum", []int{maxInt}, url.Values{"vendors": {maxText}}},
		{"mixed extremes", []int{maxInt, 0, minInt, -17, maxInt}, url.Values{"vendors": {maxText + ",0," + minText + ",-17," + maxText}}},
		{"nil", nil, url.Values{}},
		{"empty", []int{}, url.Values{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var before []int
			if tc.ids != nil {
				before = append([]int{}, tc.ids...)
			}
			service, requests := vendorRequestService(t, tc.want, `{"vendors":[{"id":"17"},{"id":"23"}]}`)
			vendors, err := service.CompareVendors(tc.ids...)
			if err != nil || len(vendors) != 2 || vendors[0].ID != "17" || vendors[1].ID != "23" {
				t.Fatalf("CompareVendors returned %v, %v", vendors, err)
			}
			if *requests != 1 {
				t.Fatalf("sent %d requests, want 1", *requests)
			}
			if !reflect.DeepEqual(tc.ids, before) {
				t.Errorf("input IDs changed: %v, want %v", tc.ids, before)
			}
		})
	}
}

type vendorComparisonReadError struct {
	err error
}

func (reader vendorComparisonReadError) Read([]byte) (int, error) {
	return 0, reader.err
}

func TestVendorComparisonErrors(t *testing.T) {
	transportError := errors.New("synthetic transport failure")
	readError := errors.New("synthetic response read failure")
	for _, tc := range []struct {
		name   string
		status int
		body   string
		err    error
	}{
		{name: "transport", err: transportError},
		{name: "read", status: http.StatusOK, err: readError},
		{name: "API", status: http.StatusBadRequest, body: `{"errors":["synthetic vendor error"]}`},
		{name: "HTTP", status: http.StatusBadGateway, body: "unavailable"},
		{name: "JSON", status: http.StatusOK, body: "{"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := NewTelematicsServiceWithOptions("example-key", time.Second, "https://example.invalid")
			requests := 0
			service.client.Client.Transport = vendorRequestTransport(func(request *http.Request) (*http.Response, error) {
				requests++
				if request.Method != http.MethodGet || request.URL.Host != "example.invalid" || request.URL.Path != vendorsEndpoint || request.URL.Query().Get("vendors") != "17,23" {
					t.Error("unexpected vendor comparison request")
				}
				if tc.name == "transport" {
					return nil, tc.err
				}
				body := ioutil.NopCloser(strings.NewReader(tc.body))
				if tc.name == "read" {
					body = ioutil.NopCloser(vendorComparisonReadError{err: tc.err})
				}
				return &http.Response{StatusCode: tc.status, Body: body, Request: request}, nil
			})
			vendors, err := service.CompareVendors(17, 23)
			if err == nil || vendors != nil || requests != 1 {
				t.Fatalf("CompareVendors = %v, %v, requests = %d", vendors, err, requests)
			}
			if tc.err != nil && !errors.Is(err, tc.err) {
				t.Errorf("error = %v, want %v", err, tc.err)
			}
			if tc.name == "API" && err.Error() != "synthetic vendor error" {
				t.Errorf("API error = %v", err)
			}
			if tc.name == "HTTP" && err != route4me.InvalidStatusCode {
				t.Errorf("HTTP error = %v, want InvalidStatusCode", err)
			}
		})
	}
}
