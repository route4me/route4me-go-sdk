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

type areaExportFixture struct {
	path, body, response string
	query                url.Values
	status               int
	headers              http.Header
	responseBody         io.ReadCloser
	transportError       error
	calls                int
}

func (fixture *areaExportFixture) RoundTrip(request *http.Request) (*http.Response, error) {
	fixture.calls++
	if request.Method != http.MethodPost || request.URL.Scheme != "https" || request.URL.Host != "example.invalid" ||
		request.URL.Path != "/modules/api/v5.0/address-book/addresses/"+fixture.path ||
		!reflect.DeepEqual(request.URL.Query(), fixture.query) || request.Header.Get("Content-Type") != "application/json" {
		return nil, fmt.Errorf("unexpected area export request")
	}
	if request.Body == nil {
		return nil, fmt.Errorf("area export body is missing")
	}
	defer request.Body.Close()
	body, err := io.ReadAll(request.Body)
	if err != nil || strings.TrimSpace(string(body)) != fixture.body || request.ContentLength != int64(len(body)) {
		return nil, fmt.Errorf("unexpected area export body")
	}
	if fixture.transportError != nil {
		return nil, fixture.transportError
	}
	responseBody := fixture.responseBody
	if responseBody == nil {
		responseBody = io.NopCloser(strings.NewReader(fixture.response))
	}
	return &http.Response{StatusCode: fixture.status, Header: fixture.headers, Body: responseBody, Request: request}, nil
}

// Replace the transport to keep examples and tests entirely in memory. For
// account requests, initialize the service with addressbook.NewV5Service(apiKey).
func newAreaExportFixture(path string, query url.Values, body string) (*addressbook.V5Service, *areaExportFixture) {
	if query == nil {
		query = url.Values{}
	}
	query.Set("api_key", "example-key")
	query.Set("format", "json")
	fixture := &areaExportFixture{path: path, query: query, body: body, status: http.StatusAccepted}
	service := addressbook.NewV5ServiceWithOptions("example-key", 37*time.Second, "https://example.invalid/modules")
	service.Client.Client.Transport = fixture
	return service, fixture
}

func ExampleV5Service_ExportByAreaIDs() {
	service, fixture := newAreaExportFixture("export-by-area-ids", nil,
		`{"territory_ids":["territory-1","territory-2"],"filename":"area-contacts.csv"}`)
	fixture.headers = http.Header{"Location": {"/exports/status/job-1"}, "X-Job-Id": {"job-1"}}
	result, err := service.ExportByAreaIDs([]string{"territory-1", "territory-2"}, "area-contacts.csv")
	if err != nil {
		fmt.Println("Area export failed:", err)
		return
	}
	// HTTP 202 acknowledges the job; the export has not been downloaded.
	fmt.Println(result.StatusCode, result.JobID, result.Location)
	// Output: 202 job-1 /exports/status/job-1
}

func ExampleV5Service_ExportByAreas() {
	filename, extension := "selected-contacts.csv", "csv"
	service, fixture := newAreaExportFixture("export-by-areas",
		url.Values{"filename": {filename}, "extension": {extension}},
		`{"filter":{"selected_areas":[{"type":"circle","value":{"center":{"lat":40.00015,"lng":-73.00028},"distance":1000}}]}}`)
	fixture.headers = http.Header{"Location": {"/exports/status/job-2"}}
	filter := &addressbook.AreaExportFilter{AreaFilter: addressbook.AreaFilter{
		SelectedAreas: []addressbook.SelectedArea{{Type: "circle", Value: json.RawMessage(`{"center":{"lat":40.00015,"lng":-73.00028},"distance":1000}`)}},
	}}
	result, err := service.ExportByAreas(filter, &addressbook.ExportOptions{Filename: &filename, Extension: &extension})
	if err != nil {
		fmt.Println("Selected-area export failed:", err)
		return
	}
	fmt.Println(result.StatusCode, result.Location)
	// Output: 202 /exports/status/job-2
}

func TestV5AddressBookAreaExportRequests(t *testing.T) {
	ids := []string{"0007", "territory/1 &", "0007"}
	service, fixture := newAreaExportFixture("export-by-area-ids", nil,
		`{"territory_ids":["0007","territory/1 \u0026","0007"],"filename":""}`)
	client := service.Client.Client
	result, err := service.ExportByAreaIDs(ids, "")
	if err != nil || result == nil || fixture.calls != 1 || !reflect.DeepEqual(ids, []string{"0007", "territory/1 &", "0007"}) {
		t.Fatalf("area IDs export = %+v, %v; calls = %d", result, err, fixture.calls)
	}
	if service.Client.Client != client || client.Transport != fixture || client.Timeout != 37*time.Second {
		t.Fatal("configured client, transport or timeout changed")
	}
	bodyFilename, queryFilename, extension := "body.csv", "query report +&.xlsx", "xlsx"
	filter := &addressbook.AreaExportFilter{
		AreaFilter: addressbook.AreaFilter{
			Query: "North & South", BoundingBox: &addressbook.BoundingBox{Top: 40.123456789, Left: -74.987654321},
			SelectedAreas: []addressbook.SelectedArea{
				{Type: "circle", Value: json.RawMessage(`{"center":{"lat":0,"lng":0},"distance":0}`)},
				{Type: "polygon", Value: json.RawMessage(`{"points":[[-74,40],[-88,30],[-90,25]]}`)},
				{Type: "rect", Value: json.RawMessage(`{"top_left":[50,90],"bottom_right":[48,70]}`)},
			},
		},
		Filename: &bodyFilename,
	}
	options := &addressbook.ExportOptions{Filename: &queryFilename, Extension: &extension}
	before, err := json.Marshal(filter)
	if err != nil {
		t.Fatal(err)
	}
	service, fixture = newAreaExportFixture("export-by-areas", url.Values{"filename": {queryFilename}, "extension": {extension}},
		`{"filter":{"query":"North \u0026 South","bounding_box":{"top":40.123456789,"left":-74.987654321,"bottom":0,"right":0},"selected_areas":[{"type":"circle","value":{"center":{"lat":0,"lng":0},"distance":0}},{"type":"polygon","value":{"points":[[-74,40],[-88,30],[-90,25]]}},{"type":"rect","value":{"top_left":[50,90],"bottom_right":[48,70]}}],"filename":"body.csv"}}`)
	result, err = service.ExportByAreas(filter, options)
	if err != nil || result == nil || fixture.calls != 1 {
		t.Fatalf("selected-area export = %+v, %v; calls = %d", result, err, fixture.calls)
	}
	after, err := json.Marshal(filter)
	if err != nil || string(before) != string(after) || *options.Filename != "query report +&.xlsx" || *options.Extension != "xlsx" {
		t.Fatal("export filter or options changed")
	}
}

func TestV5AddressBookAreaExportOptions(t *testing.T) {
	empty := ""
	filter := &addressbook.AreaExportFilter{AreaFilter: addressbook.AreaFilter{
		SelectedAreas: []addressbook.SelectedArea{{Type: "rect", Value: json.RawMessage(`{"top_left":[0,1],"bottom_right":[1,0]}`)}},
	}, Filename: &empty}
	for _, tc := range []struct {
		name    string
		options *addressbook.ExportOptions
		query   url.Values
	}{
		{"nil", nil, nil},
		{"defaults", &addressbook.ExportOptions{}, nil},
		{"explicit empty", &addressbook.ExportOptions{Filename: &empty, Extension: &empty}, url.Values{"filename": {""}, "extension": {""}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, fixture := newAreaExportFixture("export-by-areas", tc.query,
				`{"filter":{"selected_areas":[{"type":"rect","value":{"top_left":[0,1],"bottom_right":[1,0]}}],"filename":""}}`)
			if result, err := service.ExportByAreas(filter, tc.options); err != nil || result == nil || fixture.calls != 1 {
				t.Fatalf("export options = %+v, %v", result, err)
			}
		})
	}
}

var areaExportCalls = []struct {
	path, body string
	call       func(*addressbook.V5Service) (*addressbook.ExportResult, error)
}{
	{"export-by-area-ids", `{"territory_ids":["territory-1"],"filename":"contacts.csv"}`, func(service *addressbook.V5Service) (*addressbook.ExportResult, error) {
		return service.ExportByAreaIDs([]string{"territory-1"}, "contacts.csv")
	}},
	{"export-by-areas", `{"filter":{"selected_areas":[{"type":"circle","value":{"center":{"lat":0,"lng":0},"distance":1}}]}}`, func(service *addressbook.V5Service) (*addressbook.ExportResult, error) {
		return service.ExportByAreas(&addressbook.AreaExportFilter{AreaFilter: addressbook.AreaFilter{
			SelectedAreas: []addressbook.SelectedArea{{Type: "circle", Value: json.RawMessage(`{"center":{"lat":0,"lng":0},"distance":1}`)}},
		}}, nil)
	}},
}

func TestV5AddressBookAreaExportResponses(t *testing.T) {
	for _, operation := range areaExportCalls {
		for _, status := range []int{http.StatusOK, http.StatusAccepted} {
			for _, payload := range []string{"", "opaque acknowledgement", " \n{\"status\":false,\"id\":9007199254740993}\t", "column\r\nsynthetic\r\n"} {
				service, fixture := newAreaExportFixture(operation.path, nil, operation.body)
				fixture.status, fixture.response = status, payload
				fixture.headers = http.Header{"Location": {"https://other.invalid/export/job-1"}, "X-Job-Id": {"job-1"}}
				body := &v5LookupBody{Reader: strings.NewReader(payload)}
				fixture.responseBody = body
				result, err := operation.call(service)
				if err != nil || result == nil || result.StatusCode != status || result.Location != "https://other.invalid/export/job-1" || result.JobID != "job-1" || string(result.Body) != payload || fixture.calls != 1 || !body.closed {
					t.Fatalf("%s response = %+v, %v; calls = %d; closed = %v", operation.path, result, err, fixture.calls, body.closed)
				}
				fixture.responseBody, fixture.headers = nil, nil
				again, err := operation.call(service)
				if err != nil || again == nil || again.Location != "" || again.JobID != "" || string(again.Body) != payload || fixture.calls != 2 {
					t.Fatalf("response without headers = %+v, %v", again, err)
				}
				if len(result.Body) > 0 {
					result.Body[0] = '!'
					if string(again.Body) != payload {
						t.Fatal("export response bodies share mutable storage")
					}
				}
			}
		}
	}
}

func TestV5AddressBookAreaExportErrors(t *testing.T) {
	for _, operation := range areaExportCalls {
		for _, status := range []int{201, 204, 400, 404, 406, 500} {
			service, fixture := newAreaExportFixture(operation.path, nil, operation.body)
			fixture.status, fixture.response = status, `<html>synthetic failure</html>`
			body := &v5LookupBody{Reader: strings.NewReader(fixture.response)}
			fixture.responseBody = body
			result, err := operation.call(service)
			var statusError *addressbook.HTTPError
			if result != nil || !errors.Is(err, route4me.InvalidStatusCode) || !errors.As(err, &statusError) || statusError.StatusCode != status || string(statusError.Body) != fixture.response || !body.closed {
				t.Fatalf("HTTP failure = %+v, %v", result, err)
			}
		}
		for _, status := range []int{200, 202, 500} {
			service, fixture := newAreaExportFixture(operation.path, nil, operation.body)
			fixture.status = status
			body := &v5LookupBody{Reader: io.MultiReader(strings.NewReader("partial"), v5DeletionBrokenBody{})}
			fixture.responseBody = body
			if result, err := operation.call(service); result != nil || !errors.Is(err, io.ErrUnexpectedEOF) || !body.closed {
				t.Fatalf("read failure = %+v, %v", result, err)
			}
		}
		service, fixture := newAreaExportFixture(operation.path, nil, operation.body)
		failure := errors.New("synthetic export transport failure")
		fixture.transportError = failure
		if result, err := operation.call(service); result != nil || !errors.Is(err, failure) {
			t.Fatalf("transport failure = %+v, %v", result, err)
		}
	}
	service, fixture := newAreaExportFixture("", nil, "")
	for _, ids := range [][]string{nil, {}} {
		if result, err := service.ExportByAreaIDs(ids, ""); err == nil || result != nil {
			t.Fatal("empty territory selection accepted")
		}
	}
	for _, filter := range []*addressbook.AreaExportFilter{nil, {}, {AreaFilter: addressbook.AreaFilter{SelectedAreas: []addressbook.SelectedArea{}}}} {
		if result, err := service.ExportByAreas(filter, nil); err == nil || result != nil {
			t.Fatal("empty area selection accepted")
		}
	}
	invalid := &addressbook.AreaExportFilter{AreaFilter: addressbook.AreaFilter{SelectedAreas: []addressbook.SelectedArea{{Type: "circle", Value: json.RawMessage(`{`)}}}}
	if result, err := service.ExportByAreas(invalid, nil); err == nil || result != nil {
		t.Fatal("malformed area JSON accepted")
	}
	if fixture.calls != 0 {
		t.Fatal("invalid input reached the transport")
	}
}
