package geocoding

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

var geocoderMethods = []struct {
	name, method, path string
	call               func(*Service, string) ([]GeocodeResult, error)
}{
	{"GET", http.MethodGet, "/api/geocoder.php", (*Service).GetGeocodes},
	{"detailed", http.MethodGet, "/api/address.php", (*Service).GeocodeAddress},
	{"batch", http.MethodPost, "/api/geocoder.php", (*Service).BatchGeocode},
}

type geocoderMethodBody struct {
	io.Reader
	closed bool
}

func (body *geocoderMethodBody) Close() error { body.closed = true; return nil }

type geocoderMethodFixture struct {
	calls   int
	status  int
	body    *geocoderMethodBody
	failure error
}

// All values are synthetic. This transport never delegates to the network.
func newGeocoderMethodFixture(baseURL, method, path, addresses, response string) (*Service, *geocoderMethodFixture) {
	const apiKey = "synthetic +&? key"
	var service *Service
	if baseURL == "" {
		service = NewService(apiKey)
		baseURL = "https://api.route4me.com"
	} else {
		service = NewServiceWithOptions(apiKey, 11*time.Second, baseURL)
	}
	expected, err := url.Parse(baseURL)
	if err != nil {
		panic(err)
	}
	query := url.Values{"api_key": {apiKey}}
	if method == http.MethodGet {
		query.Set("format", "json")
		if path == "/api/address.php" {
			query.Set("address", addresses)
			query.Set("detailed", "true")
		} else {
			query.Set("addresses", addresses)
		}
	}
	fixture := &geocoderMethodFixture{status: http.StatusOK, body: &geocoderMethodBody{Reader: strings.NewReader(response)}}
	service.Client.Client.Transport = offlineGeocodingTransport(func(request *http.Request) (*http.Response, error) {
		fixture.calls++
		if fixture.calls != 1 || request.Method != method || request.URL.Scheme != expected.Scheme || request.URL.Host != expected.Host || request.URL.EscapedPath() != expected.EscapedPath()+path || !reflect.DeepEqual(request.URL.Query(), query) {
			return nil, errors.New("unexpected geocoder request")
		}
		var sent []byte
		if request.Body != nil {
			defer request.Body.Close()
			sent, err = io.ReadAll(request.Body)
			if err != nil {
				return nil, err
			}
		}
		if method == http.MethodGet {
			if len(sent) != 0 || request.ContentLength != 0 || request.Header.Get("Content-Type") != "" {
				return nil, errors.New("unexpected GET body")
			}
		} else {
			form, err := url.ParseQuery(string(sent))
			if err != nil || !reflect.DeepEqual(form, url.Values{"strExportFormat": {"json"}, "addresses": {addresses}}) || request.Header.Get("Content-Type") != "application/x-www-form-urlencoded" || request.Header.Get("Accept") != "application/json" || request.ContentLength != int64(len(sent)) {
				return nil, errors.New("unexpected batch form")
			}
		}
		if fixture.failure != nil {
			return nil, fixture.failure
		}
		return &http.Response{StatusCode: fixture.status, Body: fixture.body}, nil
	})
	return service, fixture
}

func TestGeocoderMethodsRequests(t *testing.T) {
	for _, operation := range geocoderMethods {
		for _, baseURL := range []string{"", "https://example.invalid/custom"} {
			for _, input := range []string{"", "Synthetic & Plus+ ?#% Street\r\nSecond Straße\n0,-12.123456789012345"} {
				service, fixture := newGeocoderMethodFixture(baseURL, operation.method, operation.path, input, `[]`)
				client, transport := service.Client.Client, service.Client.Client.Transport
				result, err := operation.call(service, input)
				if err != nil || result == nil || len(result) != 0 || fixture.calls != 1 || !fixture.body.closed {
					t.Fatalf("%s request failed: %v", operation.name, err)
				}
				wantTimeout := 11 * time.Second
				if baseURL == "" {
					wantTimeout = route4me.DefaultTimeout
				}
				if service.Client.Client != client || reflect.ValueOf(client.Transport).Pointer() != reflect.ValueOf(transport).Pointer() || client.Timeout != wantTimeout {
					t.Fatal("configured client, transport or timeout changed")
				}
			}
		}
	}
}

func TestGeocoderMethodsResponse(t *testing.T) {
	const response = `[{"name":"First","address":"Synthetic address","original":"Synthetic input","lat":0.1234567890123456789,"lng":0,"confidence":"high","bbox":[1.20,2,3,4],"coordinates":{"lat":1,"lng":2},"unknown":{"id":9007199254740993}},{"name":"Second","lat":null,"confidence":0.0000,"bbox":[{"lat":1.2,"lng":2.3}],"curbside_coordinates":[{"lat":4,"lng":5}]},{"name":"First","confidence":null}]`
	for _, operation := range geocoderMethods {
		service, fixture := newGeocoderMethodFixture("https://example.invalid", operation.method, operation.path, "synthetic", response)
		result, err := operation.call(service, "synthetic")
		if err != nil || len(result) != 3 || fixture.calls != 1 || !fixture.body.closed {
			t.Fatalf("%s decoding failed: %v", operation.name, err)
		}
		for _, tc := range []struct {
			index      int
			field, raw string
		}{
			{0, "name", `"First"`}, {0, "address", `"Synthetic address"`}, {0, "original", `"Synthetic input"`},
			{0, "lat", `0.1234567890123456789`}, {0, "lng", `0`}, {0, "confidence", `"high"`}, {0, "bbox", `[1.20,2,3,4]`},
			{0, "coordinates", `{"lat":1,"lng":2}`}, {0, "unknown", `{"id":9007199254740993}`},
			{1, "name", `"Second"`}, {1, "lat", `null`}, {1, "confidence", `0.0000`}, {1, "bbox", `[{"lat":1.2,"lng":2.3}]`},
			{1, "curbside_coordinates", `[{"lat":4,"lng":5}]`}, {2, "name", `"First"`}, {2, "confidence", `null`},
		} {
			if string(result[tc.index][tc.field]) != tc.raw {
				t.Fatal("result field, order or numeric representation changed")
			}
		}
		for _, payload := range []string{`[]`, `null`} {
			service, _ = newGeocoderMethodFixture("https://example.invalid", operation.method, operation.path, "synthetic", payload)
			result, err = operation.call(service, "synthetic")
			if err != nil || len(result) != 0 || (result == nil) != (payload == `null`) {
				t.Fatal("empty or null result changed")
			}
		}
	}
}

type geocoderMethodReadError struct{}

func (geocoderMethodReadError) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestGeocoderMethodsErrors(t *testing.T) {
	for _, operation := range geocoderMethods {
		for _, tc := range []struct {
			name, response string
			status         int
			readError      bool
		}{
			{"syntax", `[`, 200, false}, {"trailing", `[] []`, 200, false}, {"object", `{}`, 200, false},
			{"partial", `[{"name":"valid"},false]`, 200, false}, {"created", `[]`, 201, false},
			{"no content", ``, 204, false}, {"HTTP", `synthetic error`, 503, false},
			{"API", `{"errors":["synthetic error"]}`, 400, false}, {"read", `[]`, 200, true},
		} {
			t.Run(operation.name+"/"+tc.name, func(t *testing.T) {
				service, fixture := newGeocoderMethodFixture("https://example.invalid", operation.method, operation.path, "synthetic", tc.response)
				fixture.status = tc.status
				if tc.readError {
					fixture.body.Reader = io.MultiReader(fixture.body.Reader, geocoderMethodReadError{})
				}
				result, err := operation.call(service, "synthetic")
				if result != nil || err == nil || fixture.calls != 1 || !fixture.body.closed {
					t.Fatal("expected one failed request without partial results")
				}
				switch {
				case tc.readError:
					if !errors.Is(err, io.ErrUnexpectedEOF) {
						t.Fatal("read error lost")
					}
				case tc.status != 200 && operation.name == "batch":
					var statusError *HTTPError
					if !errors.As(err, &statusError) || !errors.Is(err, route4me.InvalidStatusCode) || statusError.StatusCode != tc.status || string(statusError.Body) != tc.response || strings.Contains(err.Error(), "synthetic") {
						t.Fatal("batch HTTP error status, body or message changed")
					}
				case tc.name == "API":
					if err.Error() != "synthetic error" {
						t.Fatal("shared client API error behavior changed")
					}
				case tc.status != 200:
					if !errors.Is(err, route4me.InvalidStatusCode) {
						t.Fatal("shared client HTTP error behavior changed")
					}
				case tc.name == "syntax" || tc.name == "trailing":
					var syntaxError *json.SyntaxError
					if !errors.As(err, &syntaxError) {
						t.Fatal("JSON error lost")
					}
				}
			})
		}
		service, fixture := newGeocoderMethodFixture("https://example.invalid", operation.method, operation.path, "synthetic", `[]`)
		failure := errors.New("synthetic transport error")
		fixture.failure = failure
		if result, err := operation.call(service, "synthetic"); result != nil || !errors.Is(err, failure) || fixture.calls != 1 {
			t.Fatal("transport error or request count changed")
		}
	}
	service, fixture := newGeocoderMethodFixture("https://example.invalid", http.MethodPost, "/api/geocoder.php", "synthetic", `[]`)
	fixture.status = 503
	fixture.body.Reader = geocoderMethodReadError{}
	if result, err := service.BatchGeocode("synthetic"); result != nil || !errors.Is(err, io.ErrUnexpectedEOF) || !fixture.body.closed {
		t.Fatal("batch error response read failure was lost")
	}
	service.Client.BaseURL = "https://%synthetic-invalid-host"
	if result, err := service.BatchGeocode("synthetic"); result != nil || err == nil || strings.Contains(err.Error(), "synthetic") || fixture.calls != 1 {
		t.Fatal("invalid batch URL was not safely rejected")
	}
}

func ExampleService_GetGeocodes_forward() {
	// The fixture installs an in-memory transport. For account requests, use
	// NewService with the account API key or initialize a custom Service.Client.
	service, _ := newGeocoderMethodFixture("", http.MethodGet, "/api/geocoder.php", "Synthetic Plaza", `[{"lat":12.5,"lng":-34.75}]`)
	results, err := service.GetGeocodes("Synthetic Plaza")
	if err != nil {
		fmt.Println("Geocoding failed:", err)
		return
	}
	fmt.Println(string(results[0]["lat"]), string(results[0]["lng"]))
	// Output: 12.5 -34.75
}

func ExampleService_GetGeocodes_reverse() {
	service, _ := newGeocoderMethodFixture("https://example.invalid", http.MethodGet, "/api/geocoder.php", "12.5,-34.75", `[{"name":"Synthetic Plaza"}]`)
	results, err := service.GetGeocodes("12.5,-34.75")
	if err != nil {
		fmt.Println("Geocoding failed:", err)
		return
	}
	var name string
	if err := json.Unmarshal(results[0]["name"], &name); err != nil {
		fmt.Println("Name decoding failed:", err)
		return
	}
	fmt.Println(name)
	// Output: Synthetic Plaza
}

func ExampleService_BatchGeocode_forward() {
	service, _ := newGeocoderMethodFixture("https://example.invalid", http.MethodPost, "/api/geocoder.php", "Synthetic Plaza\nSynthetic Square", `[{"lat":12.5,"lng":-34.75},{"lat":0,"lng":0}]`)
	results, err := service.BatchGeocode("Synthetic Plaza\nSynthetic Square")
	if err != nil {
		fmt.Println("Batch geocoding failed:", err)
		return
	}
	fmt.Println("Matches:", len(results))
	// Output: Matches: 2
}

func ExampleService_BatchGeocode_reverse() {
	service, _ := newGeocoderMethodFixture("https://example.invalid", http.MethodPost, "/api/geocoder.php", "12.5,-34.75\n0,0", `[{"address":"Synthetic Plaza"},{"address":"Synthetic Square"}]`)
	results, err := service.BatchGeocode("12.5,-34.75\n0,0")
	if err != nil {
		fmt.Println("Batch geocoding failed:", err)
		return
	}
	fmt.Println("Matches:", len(results))
	// Output: Matches: 2
}

func ExampleService_GeocodeAddress() {
	service, _ := newGeocoderMethodFixture("https://example.invalid", http.MethodGet, "/api/address.php", "Synthetic Plaza", `[{"name":"Synthetic Plaza","coordinates":{"lat":12.5,"lng":-34.75}}]`)
	results, err := service.GeocodeAddress("Synthetic Plaza")
	if err != nil {
		fmt.Println("Address geocoding failed:", err)
		return
	}
	fmt.Println(string(results[0]["coordinates"]))
	// Output: {"lat":12.5,"lng":-34.75}
}
