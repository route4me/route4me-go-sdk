package geocoding_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/geocoding"
)

// Every example uses a synthetic local server with a fixed response and exact
// request checks. No request is sent to Route4Me or another provider.
func geocodingExampleServer(method, path string, query url.Values, wantBody, response string) *httptest.Server {
	wantQuery := url.Values{"api_key": {"example-key"}, "format": {"json"}}
	for name, values := range query {
		wantQuery[name] = values
	}
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		defer request.Body.Close()
		body, err := io.ReadAll(request.Body)
		if err != nil || request.Method != method || request.URL.EscapedPath() != path ||
			!reflect.DeepEqual(request.URL.Query(), wantQuery) || strings.TrimSpace(string(body)) != wantBody {
			http.Error(w, "unexpected geocoding example request", http.StatusBadRequest)
			return
		}
		contentType := "application/json"
		if method == http.MethodGet {
			contentType = ""
		}
		if request.Header.Get("Content-Type") != contentType {
			http.Error(w, "unexpected geocoding content type", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, response)
	}))
}

func ExampleService_ForwardBulk() {
	// This legacy endpoint is marked obsolete in the Route4Me cURL reference.
	// The example demonstrates only the existing SDK's JSON upload contract.
	server := geocodingExampleServer(http.MethodPost, "/actions/upload/json-geocode.php", nil,
		`{"rows":[{"address":"101 Example Street","email":"operator@example.invalid","first_name":"Example","last_name":"Operator","phone":"555-0100","username":"example","web-site":"https://example.invalid"}]}`,
		`{"optimization_problem_id":"example-optimization","address_count":1,"status":true}`)
	defer server.Close()
	service := &geocoding.Service{Client: route4me.NewClientWithOptions("example-key", time.Second, server.URL)}
	result, err := service.ForwardBulk([]geocoding.Row{{
		Address: "101 Example Street", Email: "operator@example.invalid", FirstName: "Example", LastName: "Operator",
		Phone: "555-0100", Username: "example", Website: "https://example.invalid",
	}})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(result.Status, result.AddressCount, result.OptimizationProblemID)
	// Output: true 1 example-optimization
}

func ExampleService_ForwardAddress() {
	server := geocodingExampleServer(http.MethodPost, "/api/geocoder.php", url.Values{"addresses": {"101 Example Street"}}, "{}",
		`[{"lat":38.123456,"lng":-121.654321,"confidence":"high"}]`)
	defer server.Close()
	service := &geocoding.Service{Client: route4me.NewClientWithOptions("example-key", time.Second, server.URL)}
	points, err := service.ForwardAddress("101 Example Street")
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, point := range points {
		fmt.Printf("%.6f %.6f\n", point.Lat, point.Lng)
	}
	// Output: 38.123456 -121.654321
}

func ExampleService_ReverseAddress() {
	server := geocodingExampleServer(http.MethodPost, "/api/geocoder.php", url.Values{"addresses": {"38.123456,-121.654321"}}, "{}",
		`[{"lat":38.123456,"lng":-121.654321,"confidence":"high"}]`)
	defer server.Close()
	service := &geocoding.Service{Client: route4me.NewClientWithOptions("example-key", time.Second, server.URL)}
	points, err := service.ReverseAddress(38.123456, -121.654321)
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, point := range points {
		fmt.Printf("%.6f %.6f\n", point.Lat, point.Lng)
	}
	// Output: 38.123456 -121.654321
}

const rapidExampleResponse = `[{"zipcode":"00601","street_name":"EXAMPLE STREET"}]`

func printRapidAddresses(addresses []geocoding.Address, err error) {
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, address := range addresses {
		fmt.Println(address.ZipCode, address.Name)
	}
}

func ExampleRapidService_GetAddresses() {
	server := geocodingExampleServer(http.MethodGet, "/street_data/", nil, "", rapidExampleResponse)
	defer server.Close()
	service := geocoding.NewRapidServiceWithOptions("example-key", time.Second, server.URL)
	printRapidAddresses(service.GetAddresses())
	// Output: 00601 EXAMPLE STREET
}

func ExampleRapidService_GetLimitedAddresses() {
	server := geocodingExampleServer(http.MethodGet, "/street_data/5/2/", nil, "", rapidExampleResponse)
	defer server.Close()
	service := geocoding.NewRapidServiceWithOptions("example-key", time.Second, server.URL)
	printRapidAddresses(service.GetLimitedAddresses(2, 5))
	// Output: 00601 EXAMPLE STREET
}

func ExampleRapidService_GetLimitedAddressesByZipcode() {
	server := geocodingExampleServer(http.MethodGet, "/street_data/zipcode/00601/5/2/", nil, "", rapidExampleResponse)
	defer server.Close()
	service := geocoding.NewRapidServiceWithOptions("example-key", time.Second, server.URL)
	printRapidAddresses(service.GetLimitedAddressesByZipcode("00601", 2, 5))
	// Output: 00601 EXAMPLE STREET
}

func ExampleRapidService_GetAddressesByZipcodeAndHousenumber() {
	server := geocodingExampleServer(http.MethodGet, "/street_data/service/00601/17/", nil, "", rapidExampleResponse)
	defer server.Close()
	service := geocoding.NewRapidServiceWithOptions("example-key", time.Second, server.URL)
	printRapidAddresses(service.GetAddressesByZipcodeAndHousenumber("00601", 17))
	// Output: 00601 EXAMPLE STREET
}

func ExampleRapidService_GetLimitedAddressesByZipcodeAndHousenumber() {
	server := geocodingExampleServer(http.MethodGet, "/street_data/service/00601/17/5/2/", nil, "", rapidExampleResponse)
	defer server.Close()
	service := geocoding.NewRapidServiceWithOptions("example-key", time.Second, server.URL)
	printRapidAddresses(service.GetLimitedAddressesByZipcodeAndHousenumber("00601", 17, 2, 5))
	// Output: 00601 EXAMPLE STREET
}
