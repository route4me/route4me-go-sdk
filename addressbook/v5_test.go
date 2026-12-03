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

type v5DeletionTransport func(*http.Request) (*http.Response, error)

func (f v5DeletionTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

// v5DeletionExample validates a complete request and returns synthetic data.
// It never delegates to a network transport, including for a returned Location.
func v5DeletionExample(path, wantBody string, status int, headers http.Header, response string) (*addressbook.V5Service, *int) {
	service := addressbook.NewV5ServiceWithOptions("example-key", time.Second, "https://example.invalid/modules")
	calls := 0
	service.Client.Client.Transport = v5DeletionTransport(func(request *http.Request) (*http.Response, error) {
		calls++
		if calls != 1 || request.Method != http.MethodDelete || request.URL.Scheme != "https" ||
			request.URL.Host != "example.invalid" || request.URL.Path != "/modules/api/v5.0/address-book/addresses/"+path ||
			!reflect.DeepEqual(request.URL.Query(), url.Values{"api_key": {"example-key"}, "format": {"json"}}) ||
			request.Header.Get("Content-Type") != "application/json" {
			return nil, fmt.Errorf("unexpected v5 address-book deletion request")
		}
		defer request.Body.Close()
		body, err := io.ReadAll(request.Body)
		if err != nil || strings.TrimSpace(string(body)) != wantBody || request.ContentLength != int64(len(body)) {
			return nil, fmt.Errorf("unexpected v5 address-book deletion body")
		}
		return &http.Response{StatusCode: status, Header: headers, Body: io.NopCloser(strings.NewReader(response))}, nil
	})
	return service, &calls
}

func ExampleV5Service_DeleteByIDs() {
	service, _ := v5DeletionExample("delete", `{"address_ids":[101,102]}`, http.StatusOK, nil, `{"status":true}`)
	result, err := service.DeleteByIDs([]int64{101, 102})
	if err != nil {
		fmt.Println(err)
		return
	}
	if result.StatusCode == http.StatusAccepted {
		fmt.Println("queued:", result.Location)
	} else if result.Status != nil {
		fmt.Println("deleted:", *result.Status)
	}
	// Output: deleted: true
}

func ExampleV5Service_DeleteByIDs_queued() {
	service, _ := v5DeletionExample("delete", `{"address_ids":[101,102]}`, http.StatusAccepted,
		http.Header{"Location": {"/modules/api/v5.0/address-book/job-tracker/status/job-1"}, "X-Job-Id": {"job-1"}}, "")
	result, err := service.DeleteByIDs([]int64{101, 102})
	if err != nil {
		fmt.Println(err)
		return
	}
	// Acceptance does not mean the contacts have been removed.
	fmt.Println("queued:", result.JobID, result.Location)
	// Output: queued: job-1 /modules/api/v5.0/address-book/job-tracker/status/job-1
}

func ExampleV5Service_DeleteByAreas() {
	service, _ := v5DeletionExample("delete-by-areas",
		`{"filter":{"selected_areas":[{"type":"circle","value":{"center":{"lat":40.00015,"lng":80.00028},"distance":1000}}]}}`,
		http.StatusAccepted, http.Header{"Location": {"/modules/api/v5.0/address-book/job-tracker/status/job-2"}}, "")
	result, err := service.DeleteByAreas(&addressbook.AreaFilter{
		SelectedAreas: []addressbook.SelectedArea{{Type: "circle", Value: json.RawMessage(`{"center":{"lat":40.00015,"lng":80.00028},"distance":1000}`)}},
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("queued:", result.StatusCode, result.Location)
	// Output: queued: 202 /modules/api/v5.0/address-book/job-tracker/status/job-2
}

func TestV5AddressBookConstructors(t *testing.T) {
	service := addressbook.NewV5Service("example-key")
	if service.Client.APIKey != "example-key" || service.Client.BaseURL != "https://wh.route4me.com/modules" || service.Client.Client.Timeout != route4me.DefaultTimeout {
		t.Fatal("unexpected default v5 address-book settings")
	}
	service = addressbook.NewV5ServiceWithOptions("other-key", 3*time.Second, "https://example.invalid/custom")
	if service.Client.APIKey != "other-key" || service.Client.BaseURL != "https://example.invalid/custom" || service.Client.Client.Timeout != 3*time.Second {
		t.Fatal("custom v5 address-book settings were not retained")
	}
}

func TestV5AddressBookDeleteByIDs(t *testing.T) {
	for _, tc := range []struct {
		name   string
		code   int
		body   string
		status string
	}{
		{"immediate true", 200, `{"status":true}`, "true"},
		{"immediate false", 200, `{"status":false}`, "false"},
		{"missing status", 200, `{}`, "nil"},
		{"queued empty", 202, "", "nil"},
		{"queued opaque", 202, "accepted", "nil"},
		{"queued status is not completion", 202, `{"status":true}`, "nil"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			location := "https://other.invalid/status/job-1"
			service, calls := v5DeletionExample("delete", `{"address_ids":[9007199254740993,17,9007199254740993]}`, tc.code,
				http.Header{"Location": {location}, "X-Job-Id": {"job-1"}}, tc.body)
			ids := []int64{9007199254740993, 17, 9007199254740993}
			result, err := service.DeleteByIDs(ids)
			if err != nil {
				t.Fatal(err)
			}
			status := "nil"
			if result.Status != nil {
				status = fmt.Sprint(*result.Status)
			}
			if result.StatusCode != tc.code || status != tc.status || result.Location != location || result.JobID != "job-1" || string(result.Body) != tc.body || *calls != 1 {
				t.Fatalf("deletion result = %+v, status=%s, requests=%d", result, status, *calls)
			}
			if !reflect.DeepEqual(ids, []int64{9007199254740993, 17, 9007199254740993}) {
				t.Fatal("input IDs changed")
			}
		})
	}
}

func TestV5AddressBookDeleteByAreas(t *testing.T) {
	filter := &addressbook.AreaFilter{
		Query:       "North & South",
		BoundingBox: &addressbook.BoundingBox{Top: 40.123456789, Left: -74.987654321, Bottom: 0, Right: 0},
		SelectedAreas: []addressbook.SelectedArea{
			{Type: "circle", Value: json.RawMessage(`{"center":{"lat":0,"lng":0},"distance":0}`)},
			{Type: "polygon", Value: json.RawMessage(`{"points":[[-74,40],[-88,30],[-90,25]]}`)},
			{Type: "rect", Value: json.RawMessage(`{"top_left":[50,90],"bottom_right":[48,70]}`)},
		},
	}
	want := `{"filter":{"query":"North \u0026 South","bounding_box":{"top":40.123456789,"left":-74.987654321,"bottom":0,"right":0},"selected_areas":[{"type":"circle","value":{"center":{"lat":0,"lng":0},"distance":0}},{"type":"polygon","value":{"points":[[-74,40],[-88,30],[-90,25]]}},{"type":"rect","value":{"top_left":[50,90],"bottom_right":[48,70]}}]}}`
	before, err := json.Marshal(filter)
	if err != nil {
		t.Fatal(err)
	}
	service, calls := v5DeletionExample("delete-by-areas", want, 202, http.Header{"Location": {"/status/job-2"}}, "")
	result, err := service.DeleteByAreas(filter)
	if err != nil || result.Status != nil || result.StatusCode != 202 || result.Location != "/status/job-2" || result.JobID != "" || len(result.Body) != 0 || *calls != 1 {
		t.Fatalf("area deletion = (%+v, %v), requests=%d", result, err, *calls)
	}
	after, err := json.Marshal(filter)
	if err != nil || string(before) != string(after) {
		t.Fatal("area filter changed")
	}
}

type v5DeletionBrokenBody struct{}

func (v5DeletionBrokenBody) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestV5AddressBookDeletionErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		call func(*addressbook.V5Service) (*addressbook.DeletionResult, error)
	}{
		{"IDs", func(service *addressbook.V5Service) (*addressbook.DeletionResult, error) {
			return service.DeleteByIDs([]int64{17})
		}},
		{"areas", func(service *addressbook.V5Service) (*addressbook.DeletionResult, error) {
			return service.DeleteByAreas(&addressbook.AreaFilter{SelectedAreas: []addressbook.SelectedArea{{Type: "circle", Value: json.RawMessage(`{"center":{"lat":0,"lng":0},"distance":1}`)}}})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := addressbook.NewV5Service("example-key")
			failure := errors.New("synthetic transport failure")
			service.Client.Client.Transport = v5DeletionTransport(func(*http.Request) (*http.Response, error) { return nil, failure })
			if result, err := tc.call(service); result != nil || !errors.Is(err, failure) {
				t.Fatalf("transport failure = (%+v, %v)", result, err)
			}
			for _, status := range []int{200, 202, 404} {
				service.Client.Client.Transport = v5DeletionTransport(func(*http.Request) (*http.Response, error) {
					return &http.Response{StatusCode: status, Body: io.NopCloser(io.MultiReader(strings.NewReader("partial"), v5DeletionBrokenBody{}))}, nil
				})
				if result, err := tc.call(service); result != nil || !errors.Is(err, io.ErrUnexpectedEOF) {
					t.Fatalf("HTTP %d read failure = (%+v, %v)", status, result, err)
				}
			}
			statuses := []int{201, 204, 303, 404, 406, 500}
			if tc.name == "areas" {
				statuses = append(statuses, 200)
			}
			for _, status := range statuses {
				body := `{"errors":["synthetic failure"]}`
				service.Client.Client.Transport = v5DeletionTransport(func(*http.Request) (*http.Response, error) {
					return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
				})
				result, err := tc.call(service)
				var responseError *addressbook.HTTPError
				if result != nil || !errors.As(err, &responseError) || !errors.Is(err, route4me.InvalidStatusCode) || responseError.StatusCode != status || string(responseError.Body) != body {
					t.Fatalf("HTTP failure = (%+v, %v)", result, err)
				}
			}
		})
	}
	for _, body := range []string{"", "{", `{"status":"true"}`} {
		service, _ := v5DeletionExample("delete", `{"address_ids":[17]}`, 200, nil, body)
		if result, err := service.DeleteByIDs([]int64{17}); result != nil || err == nil {
			t.Fatalf("invalid JSON response = (%+v, %v)", result, err)
		}
	}
}

func TestV5AddressBookDeletionInvalidInput(t *testing.T) {
	service := addressbook.NewV5Service("example-key")
	calls := 0
	service.Client.Client.Transport = v5DeletionTransport(func(*http.Request) (*http.Response, error) {
		calls++
		return nil, errors.New("unexpected request")
	})
	for _, ids := range [][]int64{nil, {}} {
		if result, err := service.DeleteByIDs(ids); result != nil || err == nil {
			t.Fatal("empty ID selection was accepted")
		}
	}
	for _, filter := range []*addressbook.AreaFilter{nil, {}, {SelectedAreas: []addressbook.SelectedArea{}}} {
		if result, err := service.DeleteByAreas(filter); result != nil || err == nil {
			t.Fatal("empty area selection was accepted")
		}
	}
	filter := &addressbook.AreaFilter{SelectedAreas: []addressbook.SelectedArea{{Type: "circle", Value: json.RawMessage(`{`)}}}
	if result, err := service.DeleteByAreas(filter); result != nil || err == nil {
		t.Fatal("invalid area JSON was accepted")
	}
	if calls != 0 {
		t.Fatalf("invalid input made %d requests", calls)
	}
}
