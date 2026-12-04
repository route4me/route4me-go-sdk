package routing_test

import (
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/routing"
)

type destinationDeleteFixture struct {
	baseURL      string
	csv          string
	status       int
	headers      http.Header
	body         *noteFileReader
	transportErr error
	calls        int
}

func (fixture *destinationDeleteFixture) RoundTrip(request *http.Request) (*http.Response, error) {
	fixture.calls++
	if fixture.calls != 1 || request.Method != http.MethodPost || request.URL.Scheme+"://"+request.URL.Host+request.URL.Path != fixture.baseURL+"/actions/route/delete_route_destination.php" ||
		!reflect.DeepEqual(request.URL.Query(), url.Values{"api_key": {"synthetic +&key"}, "format": {"json"}}) ||
		request.Header.Get("Accept") != "application/json" || request.Header.Get("Authorization") != "" || request.Body == nil || request.GetBody != nil {
		return nil, errors.New("unexpected destination deletion request")
	}
	defer request.Body.Close()
	data, err := io.ReadAll(request.Body)
	if err != nil || request.ContentLength != int64(len(data)) {
		return nil, errors.New("unexpected destination deletion body length")
	}
	mediaType, params, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/form-data" || params["boundary"] == "" {
		return nil, errors.New("missing deletion multipart boundary")
	}
	reader := multipart.NewReader(strings.NewReader(string(data)), params["boundary"])
	part, err := reader.NextPart()
	if err != nil || part.FormName() != "route_destination_ids" || part.FileName() != "" {
		return nil, errors.New("unexpected deletion multipart field")
	}
	value, err := io.ReadAll(part)
	if err != nil || string(value) != fixture.csv {
		return nil, errors.New("destination ID encoding changed")
	}
	if _, err := reader.NextPart(); err != io.EOF {
		return nil, errors.New("unexpected extra deletion form field")
	}
	if fixture.transportErr != nil {
		return nil, fixture.transportErr
	}
	return &http.Response{StatusCode: fixture.status, Header: fixture.headers, Body: fixture.body, Request: request}, nil
}

func newDestinationDeleteFixture(csv, response string) (*routing.Service, *destinationDeleteFixture) {
	fixture := &destinationDeleteFixture{
		baseURL: "https://example.invalid/prefix", csv: csv, status: http.StatusOK,
		headers: http.Header{"Content-Type": {"application/json"}}, body: &noteFileReader{Reader: strings.NewReader(response)},
	}
	client := route4me.NewClientWithOptions("synthetic +&key", 11*time.Second, fixture.baseURL)
	client.Client.Transport = fixture
	return &routing.Service{Client: client}, fixture
}

func TestRouteDestinationDeleteRequest(t *testing.T) {
	for _, tc := range []struct {
		ids []int64
		csv string
	}{
		{[]int64{701}, "701"},
		{[]int64{9007199254740993, 9223372036854775807, 701, 9007199254740993, -9223372036854775808, 0}, "9007199254740993,9223372036854775807,701,9007199254740993,-9223372036854775808,0"},
	} {
		for _, status := range []int{200, 201, 202, 204} {
			for _, body := range []string{"", `{"deleted":false,"id":9007199254740993}`, "not JSON\x00\n"} {
				service, fixture := newDestinationDeleteFixture(tc.csv, body)
				fixture.status = status
				before := append([]int64(nil), tc.ids...)
				client, httpClient := service.Client, service.Client.Client
				result, err := service.DeleteRouteDestinations(tc.ids)
				if err != nil || result == nil || result.StatusCode != status || string(result.Body) != body || result.Headers.Get("Content-Type") != "application/json" || fixture.calls != 1 || !fixture.body.closed {
					t.Fatal("raw destination deletion response or closure changed")
				}
				result.Headers.Set("Content-Type", "changed")
				if fixture.headers.Get("Content-Type") != "application/json" || !reflect.DeepEqual(tc.ids, before) || service.Client != client || client.Client != httpClient || httpClient.Transport != fixture || httpClient.Timeout != 11*time.Second || client.BaseURL != fixture.baseURL || client.APIKey != "synthetic +&key" {
					t.Fatal("destination deletion mutated caller state")
				}
			}
		}
	}
}

func TestRouteDestinationDeleteErrors(t *testing.T) {
	cause := errors.New("synthetic transport detail")
	for _, failure := range []string{"transport", "read", "http-read", "http", "205", "302", "307", "308"} {
		t.Run(failure, func(t *testing.T) {
			service, fixture := newDestinationDeleteFixture("701,701", "partial")
			switch failure {
			case "transport":
				fixture.transportErr = cause
			case "http", "http-read":
				fixture.status = http.StatusBadRequest
			case "205":
				fixture.status = http.StatusResetContent
			case "302":
				fixture.status = http.StatusFound
			case "307":
				fixture.status = http.StatusTemporaryRedirect
			case "308":
				fixture.status = http.StatusPermanentRedirect
			}
			if failure == "read" || failure == "http-read" {
				fixture.body.Reader = io.MultiReader(strings.NewReader("partial"), noteReadFailure{})
			}
			fixture.headers.Set("Location", "https://elsewhere.invalid/delete")
			redirects := 0
			policy := errors.New("original redirect policy")
			service.Client.Client.CheckRedirect = func(*http.Request, []*http.Request) error { redirects++; return policy }
			result, err := service.DeleteRouteDestinations([]int64{701, 701})
			if err == nil || fixture.calls != 1 || redirects != 0 || (failure != "transport" && !fixture.body.closed) || service.Client.Client.CheckRedirect(nil, nil) != policy || redirects != 1 {
				t.Fatal("deletion replayed or changed closure/redirect policy")
			}
			if failure == "transport" {
				var urlErr *url.Error
				if result != nil || !errors.Is(err, cause) || !errors.As(err, &urlErr) || strings.Contains(err.Error(), "api_key") || strings.Contains(err.Error(), "synthetic") {
					t.Fatal("transport cause lost or credential-bearing URL rendered")
				}
				return
			}
			if result == nil || result.StatusCode != fixture.status || string(result.Body) != "partial" || result.Headers.Get("Location") != "https://elsewhere.invalid/delete" {
				t.Fatal("failure response bytes, status or headers lost")
			}
			if failure == "read" || failure == "http-read" {
				if !errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, route4me.InvalidStatusCode) {
					t.Fatal("read error did not take precedence")
				}
			} else {
				var httpErr *routing.RouteDestinationDeleteHTTPError
				if !errors.Is(err, route4me.InvalidStatusCode) || !errors.As(err, &httpErr) || httpErr.StatusCode != fixture.status || strings.Contains(err.Error(), "partial") {
					t.Fatal("HTTP error status changed or response body rendered")
				}
			}
		})
	}
}

func TestRouteDestinationDeleteInvalidInput(t *testing.T) {
	service, fixture := newDestinationDeleteFixture("", "")
	for _, ids := range [][]int64{nil, {}} {
		if result, err := service.DeleteRouteDestinations(ids); err == nil || result != nil {
			t.Fatal("empty destination list accepted")
		}
	}
	service.Client.BaseURL = ":invalid"
	if result, err := service.DeleteRouteDestinations([]int64{701}); err == nil || result != nil || strings.Contains(err.Error(), ":invalid") {
		t.Fatal("invalid URL accepted or rendered")
	}
	if fixture.calls != 0 {
		t.Fatal("invalid request reached transport")
	}
}

type destinationDeleteTransport func(*http.Request) (*http.Response, error)

func (transport destinationDeleteTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

func TestRouteDestinationDeleteLegacyCompatibility(t *testing.T) {
	client := route4me.NewClient("synthetic +&key")
	calls := 0
	client.Client.Transport = destinationDeleteTransport(func(request *http.Request) (*http.Response, error) {
		calls++
		if calls != 1 || request.Method != http.MethodDelete || request.URL.Scheme+"://"+request.URL.Host != route4me.BaseURL || request.URL.Path != "/api.v4/address.php" ||
			!reflect.DeepEqual(request.URL.Query(), url.Values{"api_key": {"synthetic +&key"}, "format": {"json"}, "optimization_problem_id": {"synthetic-optimization"}, "route_destination_id": {"9007199254740993"}}) {
			return nil, errors.New("legacy single-destination deletion changed")
		}
		defer request.Body.Close()
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"deleted":true,"route_destination_id":9007199254740993}`)), Request: request}, nil
	})
	service := &routing.Service{Client: client}
	id, err := service.DeleteAddress("synthetic-optimization", "9007199254740993")
	if err != nil || id == nil || id.String() != "9007199254740993" || calls != 1 || client.BaseURL != route4me.BaseURL {
		t.Fatal("legacy deletion result or default host changed")
	}
}

func ExampleService_DeleteRouteDestinations() {
	// Select the published host explicitly. This strict in-memory transport
	// replaces HTTP entirely; the example never deletes real destinations.
	client := route4me.NewClientWithOptions("synthetic +&key", 10*time.Second, "https://api.route4me.com")
	client.Client.Transport = &destinationDeleteFixture{
		baseURL: "https://api.route4me.com", csv: "701,702,701", status: http.StatusOK,
		body: &noteFileReader{Reader: strings.NewReader(`{"synthetic_acknowledgment":true}`)},
	}
	service := &routing.Service{Client: client}
	result, err := service.DeleteRouteDestinations([]int64{701, 702, 701})
	if err != nil {
		fmt.Println("Delete destinations failed:", err)
		return
	}
	// Inspect the raw application response instead of inferring a deleted count.
	fmt.Printf("HTTP %d: %s\n", result.StatusCode, result.Body)
	// Output: HTTP 200: {"synthetic_acknowledgment":true}
}
