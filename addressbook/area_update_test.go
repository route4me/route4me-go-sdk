package addressbook_test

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
	"github.com/route4me/route4me-go-sdk/addressbook"
)

// areaUpdateFixture replaces every request with one strict in-memory response,
// including when verifying the default published host. It has no network path.
func areaUpdateFixture(baseURL, wantBody string, status int, response, location string) (*addressbook.V5Service, *v5LookupBody, *int) {
	var service *addressbook.V5Service
	if baseURL == "" {
		service = addressbook.NewV5Service("example-key")
		baseURL = "https://wh.route4me.com/modules"
	} else {
		service = addressbook.NewV5ServiceWithOptions("example-key", 3*time.Second, baseURL)
	}
	wantURL, err := url.Parse(baseURL + "/api/v5.0/address-book/addresses/update-by-areas")
	if err != nil {
		panic(err)
	}
	body := &v5LookupBody{Reader: strings.NewReader(response)}
	calls := 0
	service.Client.Client.Transport = v5DeletionTransport(func(request *http.Request) (*http.Response, error) {
		calls++
		if calls != 1 || request.Method != http.MethodPut || request.URL.Scheme != wantURL.Scheme || request.URL.Host != wantURL.Host ||
			request.URL.EscapedPath() != wantURL.EscapedPath() || !reflect.DeepEqual(request.URL.Query(), url.Values{"api_key": {"example-key"}, "format": {"json"}}) ||
			request.Header.Get("Content-Type") != "application/json" || request.Body == nil {
			return nil, errors.New("unexpected area update request")
		}
		defer request.Body.Close()
		sent, err := io.ReadAll(request.Body)
		if err != nil || strings.TrimSpace(string(sent)) != wantBody || request.ContentLength != int64(len(sent)) {
			return nil, errors.New("unexpected area update payload")
		}
		return &http.Response{StatusCode: status, Header: http.Header{"Location": {location}}, Body: body}, nil
	})
	return service, body, &calls
}

func TestV5AddressBookAreaUpdateRequests(t *testing.T) {
	filter := &addressbook.AreaFilter{
		Query: "Depot", BoundingBox: &addressbook.BoundingBox{Top: 40.123456789, Left: -74.25},
		SelectedAreas: []addressbook.SelectedArea{
			{Type: "circle", Value: json.RawMessage(`{"center":{"lat":40.1234567890123456789,"lng":0},"distance":0}`)},
			{Type: "polygon", Value: json.RawMessage(`{"points":[[-74,40],[-88,30],[-90,25]]}`)},
			{Type: "rect", Value: json.RawMessage(`{"top_left":[50,90],"bottom_right":[48,70]}`)},
		},
	}
	fields := addressbook.V5ContactFields{
		"address_alias": json.RawMessage(`""`), "address_custom_data": json.RawMessage(`{"priority":0,"labels":[],"cleared":null}`),
		"eligible_depot": json.RawMessage(`false`), "eligible_pickup": json.RawMessage(`true`),
		"local_time_window_start": json.RawMessage(`0`), "member_id": json.RawMessage(`9007199254740993`),
	}
	want := `{"filter":{"query":"Depot","bounding_box":{"top":40.123456789,"left":-74.25,"bottom":0,"right":0},"selected_areas":[{"type":"circle","value":{"center":{"lat":40.1234567890123456789,"lng":0},"distance":0}},{"type":"polygon","value":{"points":[[-74,40],[-88,30],[-90,25]]}},{"type":"rect","value":{"top_left":[50,90],"bottom_right":[48,70]}}]},"data":{"address_alias":"","address_custom_data":{"priority":0,"labels":[],"cleared":null},"eligible_depot":false,"eligible_pickup":true,"local_time_window_start":0,"member_id":9007199254740993}}`
	beforeFilter, _ := json.Marshal(filter)
	beforeFields, _ := json.Marshal(fields)
	for _, baseURL := range []string{"", "https://example.invalid/custom/modules"} {
		service, body, calls := areaUpdateFixture(baseURL, want, 202, "", "/jobs/status/synthetic")
		client := service.Client.Client
		result, err := service.UpdateByAreas(filter, fields)
		if err != nil || result == nil || result.StatusCode != 202 || result.Location != "/jobs/status/synthetic" || len(result.Body) != 0 || *calls != 1 || !body.closed {
			t.Fatalf("area update = (%v, %v), calls=%d", result, err, *calls)
		}
		wantTimeout := 3 * time.Second
		if baseURL == "" {
			wantTimeout = route4me.DefaultTimeout
		}
		afterFilter, _ := json.Marshal(filter)
		afterFields, _ := json.Marshal(fields)
		if string(beforeFilter) != string(afterFilter) || string(beforeFields) != string(afterFields) ||
			service.Client.Client != client || client.Timeout != wantTimeout {
			t.Fatal("area update changed its input, client or timeout")
		}
	}
}

func TestV5AddressBookAreaUpdateResponses(t *testing.T) {
	filter := &addressbook.AreaFilter{SelectedAreas: []addressbook.SelectedArea{{Type: "circle", Value: json.RawMessage(`{"center":{"lat":0,"lng":0},"distance":1}`)}}}
	fields := addressbook.V5ContactFields{"address_alias": nil}
	want := `{"filter":{"selected_areas":[{"type":"circle","value":{"center":{"lat":0,"lng":0},"distance":1}}]},"data":{"address_alias":null}}`
	for _, status := range []int{200, 202} {
		for _, response := range []string{"", "opaque acknowledgment", " \n{\"status\":false,\"id\":9007199254740993}\t", `{"status":1}`} {
			for _, location := range []string{"", "/job/status/synthetic", "https://other.invalid/job/status/synthetic"} {
				service, body, calls := areaUpdateFixture("https://example.invalid/modules", want, status, response, location)
				result, err := service.UpdateByAreas(filter, fields)
				if err != nil || result == nil || result.StatusCode != status || result.Location != location || string(result.Body) != response || *calls != 1 || !body.closed {
					t.Fatalf("acknowledgment = (%v, %v), calls=%d", result, err, *calls)
				}
				// A second call must not reuse mutable storage owned by the first.
				*calls = 0
				body.Reader, body.closed = strings.NewReader(response), false
				again, err := service.UpdateByAreas(filter, fields)
				if err != nil || again == nil || string(again.Body) != response || *calls != 1 || !body.closed {
					t.Fatalf("second acknowledgment = (%v, %v)", again, err)
				}
				if len(result.Body) > 0 {
					result.Body[0] = '!'
					if string(again.Body) != response {
						t.Fatal("area update response bodies share storage")
					}
				}
			}
		}
	}
}

func TestV5AddressBookAreaUpdateErrors(t *testing.T) {
	filter := &addressbook.AreaFilter{SelectedAreas: []addressbook.SelectedArea{{Type: "rect", Value: json.RawMessage(`{"top_left":[0,1],"bottom_right":[1,0]}`)}}}
	fields := addressbook.V5ContactFields{"address_alias": json.RawMessage(`"Depot"`)}
	want := `{"filter":{"selected_areas":[{"type":"rect","value":{"top_left":[0,1],"bottom_right":[1,0]}}]},"data":{"address_alias":"Depot"}}`
	for _, status := range []int{201, 204, 400, 404, 406, 500} {
		response := `{"errors":["synthetic area update rejection"]}`
		service, body, calls := areaUpdateFixture("https://example.invalid/modules", want, status, response, "")
		result, err := service.UpdateByAreas(filter, fields)
		var httpError *addressbook.HTTPError
		if result != nil || !errors.As(err, &httpError) || !errors.Is(err, route4me.InvalidStatusCode) || httpError.StatusCode != status ||
			string(httpError.Body) != response || *calls != 1 || !body.closed || strings.Contains(err.Error(), "synthetic area update rejection") {
			t.Fatalf("HTTP failure = (%v, %v)", result, err)
		}
	}
	for _, status := range []int{200, 202, 406} {
		service, body, _ := areaUpdateFixture("https://example.invalid/modules", want, status, "", "")
		body.Reader = io.MultiReader(strings.NewReader("partial"), v5DeletionBrokenBody{})
		if result, err := service.UpdateByAreas(filter, fields); result != nil || !errors.Is(err, io.ErrUnexpectedEOF) || !body.closed {
			t.Fatalf("read failure = (%v, %v)", result, err)
		}
	}
	service, _, _ := areaUpdateFixture("https://example.invalid/modules", want, 202, "", "")
	failure := errors.New("synthetic area update transport failure")
	service.Client.Client.Transport = v5DeletionTransport(func(*http.Request) (*http.Response, error) { return nil, failure })
	if result, err := service.UpdateByAreas(filter, fields); result != nil || !errors.Is(err, failure) {
		t.Fatalf("transport failure = (%v, %v)", result, err)
	}
	service, _, calls := areaUpdateFixture("https://example.invalid/modules", "", 202, "", "")
	for _, invalid := range []*addressbook.AreaFilter{nil, {}, {SelectedAreas: []addressbook.SelectedArea{}}} {
		if result, err := service.UpdateByAreas(invalid, fields); result != nil || err == nil {
			t.Fatal("empty area selection accepted")
		}
	}
	for _, invalid := range []addressbook.V5ContactFields{nil, {}, {"address_alias": json.RawMessage(`{`)}} {
		if result, err := service.UpdateByAreas(filter, invalid); result != nil || err == nil {
			t.Fatal("empty or malformed update fields accepted")
		}
	}
	invalid := &addressbook.AreaFilter{SelectedAreas: []addressbook.SelectedArea{{Type: "circle", Value: json.RawMessage(`{`)}}}
	if result, err := service.UpdateByAreas(invalid, fields); result != nil || err == nil || *calls != 0 {
		t.Fatal("invalid area JSON accepted or invalid input reached the transport")
	}
}

func ExampleV5Service_UpdateByAreas() {
	// This transport supplies synthetic data. Initialize NewV5Service with
	// your API key for application requests to the published address-book host.
	service, _, _ := areaUpdateFixture("https://example.invalid/modules",
		`{"filter":{"selected_areas":[{"type":"circle","value":{"center":{"lat":40,"lng":-74},"distance":1000}}]},"data":{"address_alias":"Area Depot","eligible_depot":true}}`,
		202, "", "/jobs/status/synthetic-update")
	filter := &addressbook.AreaFilter{SelectedAreas: []addressbook.SelectedArea{
		{Type: "circle", Value: json.RawMessage(`{"center":{"lat":40,"lng":-74},"distance":1000}`)},
	}}
	result, err := service.UpdateByAreas(filter, addressbook.V5ContactFields{
		"address_alias": json.RawMessage(`"Area Depot"`), "eligible_depot": json.RawMessage(`true`),
	})
	if err != nil {
		fmt.Println("Area update failed:", err)
		return
	}
	// HTTP 202 acknowledges a queued job; it does not confirm completed updates.
	fmt.Println(result.StatusCode, result.Location)
	// Output: 202 /jobs/status/synthetic-update
}
