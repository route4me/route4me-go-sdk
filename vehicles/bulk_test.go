package vehicles_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/vehicles"
)

var vehicleBulkCalls = []struct {
	name string
	call func(*vehicles.V5Service, []string) (*vehicles.BulkResponse, error)
}{
	{"activate", (*vehicles.V5Service).BulkActivate},
	{"deactivate", (*vehicles.V5Service).BulkDeactivate},
	{"delete", (*vehicles.V5Service).BulkDelete},
	{"restore", (*vehicles.V5Service).BulkRestore},
}

type bulkTransport func(*http.Request) (*http.Response, error)

func (transport bulkTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

type bulkBody struct {
	io.Reader
	closed bool
}

func (body *bulkBody) Close() error { body.closed = true; return nil }

type bulkFixture struct {
	calls   int
	status  int
	body    *bulkBody
	headers http.Header
	failure error
}

// This fixture verifies one complete request and never delegates to a network.
func newBulkFixture(baseURL, operation string, ids []string, response string) (*vehicles.V5Service, *bulkFixture) {
	const key = "synthetic +&? key"
	var service *vehicles.V5Service
	if baseURL == "" {
		service = vehicles.NewV5Service(key)
		baseURL = "https://wh.route4me.com/modules"
	} else {
		service = vehicles.NewV5ServiceWithOptions(key, 7*time.Second, baseURL)
	}
	expected, err := url.Parse(baseURL)
	if err != nil {
		panic(err)
	}
	query := url.Values{"api_key": {key}, "format": {"json"}}
	for index, id := range ids {
		query.Set("vehicle_ids["+strconv.Itoa(index)+"]", id)
	}
	fixture := &bulkFixture{status: http.StatusAccepted, body: &bulkBody{Reader: strings.NewReader(response)}, headers: http.Header{}}
	service.Client.Client.Transport = bulkTransport(func(request *http.Request) (*http.Response, error) {
		fixture.calls++
		if fixture.calls != 1 || request.Method != http.MethodPost || request.URL.Scheme != expected.Scheme ||
			request.URL.Host != expected.Host || request.URL.EscapedPath() != expected.EscapedPath()+"/api/v5.0/vehicles/bulk/"+operation ||
			!reflect.DeepEqual(request.URL.Query(), query) || request.ContentLength != 0 || request.Header.Get("Content-Type") != "" {
			return nil, errors.New("unexpected vehicle bulk request")
		}
		if request.Body != nil {
			defer request.Body.Close()
			body, err := io.ReadAll(request.Body)
			if err != nil || len(body) != 0 {
				return nil, errors.New("unexpected vehicle bulk body")
			}
		}
		if fixture.failure != nil {
			return nil, fixture.failure
		}
		return &http.Response{StatusCode: fixture.status, Header: fixture.headers, Body: fixture.body}, nil
	})
	return service, fixture
}

func TestV5VehiclesBulkRequests(t *testing.T) {
	ids := []string{"van/1 ?#%+&", "van-2", "van/1 ?#%+&", "", "車", "5", "6", "7", "8", "9", "10", "11"}
	original := append([]string(nil), ids...)
	for _, operation := range vehicleBulkCalls {
		for _, baseURL := range []string{"", "https://example.invalid/custom/modules"} {
			t.Run(operation.name+baseURL, func(t *testing.T) {
				service, fixture := newBulkFixture(baseURL, operation.name, ids, `{}`)
				client, transport := service.Client.Client, service.Client.Client.Transport
				result, err := operation.call(service, ids)
				if err != nil || result == nil || result.StatusCode != http.StatusAccepted || string(result.Body) != `{}` || fixture.calls != 1 || !fixture.body.closed {
					t.Fatalf("bulk request failed: %v", err)
				}
				wantTimeout := 7 * time.Second
				if baseURL == "" {
					wantTimeout = route4me.DefaultTimeout
				}
				if service.Client.Client != client || reflect.ValueOf(client.Transport).Pointer() != reflect.ValueOf(transport).Pointer() || client.Timeout != wantTimeout || !reflect.DeepEqual(ids, original) {
					t.Fatal("caller IDs, configured client, transport or timeout changed")
				}
			})
		}
	}
}

func TestV5VehiclesBulkOmittedIDs(t *testing.T) {
	for _, operation := range vehicleBulkCalls {
		for _, ids := range [][]string{nil, {}} {
			service, fixture := newBulkFixture("https://example.invalid", operation.name, nil, `{}`)
			result, err := operation.call(service, ids)
			if operation.name == "delete" {
				if err == nil || result != nil || fixture.calls != 0 {
					t.Fatal("bulk deletion accepted an omitted selection")
				}
			} else if err != nil || result == nil || fixture.calls != 1 || !fixture.body.closed {
				t.Fatalf("%s omitted selection failed: %v", operation.name, err)
			}
		}
	}
}

func TestV5VehiclesBulkResponses(t *testing.T) {
	const response = " \n" + `{"status":false,"job_id":"example-job","unknown":{"count":9007199254740993,"decimal":1.2300,"value":null},"next":"https://example.invalid/job"}` + "\t "
	for _, operation := range vehicleBulkCalls {
		service, fixture := newBulkFixture("https://example.invalid", operation.name, []string{"van-1"}, response)
		fixture.headers.Set("X-Job-Id", "example-job")
		fixture.headers.Set("Location", "https://other.invalid/jobs/example-job")
		fixture.headers["X-Extra"] = []string{"first", "second"}
		result, err := operation.call(service, []string{"van-1"})
		if err != nil || result == nil || result.StatusCode != http.StatusAccepted || string(result.Body) != response || fixture.calls != 1 || !fixture.body.closed || !reflect.DeepEqual(result.Headers, fixture.headers) {
			t.Fatalf("%s acknowledgment failed: %v", operation.name, err)
		}
		result.Headers["X-Extra"][0] = "changed"
		if fixture.headers.Get("X-Extra") != "first" {
			t.Fatal("response headers share underlying storage")
		}
		if cap(result.Body) != len(result.Body) {
			t.Fatal("response exposes spare body capacity")
		}
		result.Body[0] = '\t'
		otherService, _ := newBulkFixture("https://example.invalid", operation.name, []string{"van-1"}, response)
		other, err := operation.call(otherService, []string{"van-1"})
		if err != nil || other == nil || string(other.Body) != response {
			t.Fatal("response body storage is not independent")
		}
	}
}

type bulkReadError struct{}

func (bulkReadError) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestV5VehiclesBulkErrors(t *testing.T) {
	for _, operation := range vehicleBulkCalls {
		for _, tc := range []struct {
			name, body string
			status     int
			readError  bool
		}{
			{"empty", "", 202, false},
			{"null", `null`, 202, false},
			{"array", `[]`, 202, false},
			{"string", `"value"`, 202, false},
			{"number", `1`, 202, false},
			{"bool", `false`, 202, false},
			{"syntax", `{`, 202, false},
			{"trailing", `{} {}`, 202, false},
			{"OK", `{}`, 200, false},
			{"created", `{}`, 201, false},
			{"no content", "", 204, false},
			{"not found", `{"error":"synthetic"}`, 404, false},
			{"invalid", `{"error":"synthetic"}`, 406, false},
			{"server", `unavailable`, 503, false},
			{"accepted read", `{}`, 202, true},
			{"error read", `{}`, 406, true},
		} {
			t.Run(operation.name+"/"+tc.name, func(t *testing.T) {
				service, fixture := newBulkFixture("https://example.invalid", operation.name, []string{"van-1"}, tc.body)
				fixture.status = tc.status
				if tc.readError {
					fixture.body.Reader = io.MultiReader(fixture.body.Reader, bulkReadError{})
				}
				result, err := operation.call(service, []string{"van-1"})
				if err == nil || result != nil || fixture.calls != 1 || !fixture.body.closed {
					t.Fatal("expected one failed request with no partial result")
				}
				if tc.readError {
					if !errors.Is(err, io.ErrUnexpectedEOF) {
						t.Fatal("read error was lost")
					}
				} else if tc.status != http.StatusAccepted {
					var httpError *vehicles.HTTPError
					if !errors.As(err, &httpError) || httpError.StatusCode != tc.status || string(httpError.Body) != tc.body || !errors.Is(err, route4me.InvalidStatusCode) {
						t.Fatal("HTTP status or body was lost")
					}
				} else if tc.name == "syntax" || tc.name == "trailing" {
					var syntaxError *json.SyntaxError
					if !errors.As(err, &syntaxError) {
						t.Fatal("JSON syntax error was lost")
					}
				}
			})
		}
		service, fixture := newBulkFixture("https://example.invalid", operation.name, []string{"van-1"}, `{}`)
		failure := errors.New("synthetic transport failure")
		fixture.failure = failure
		if result, err := operation.call(service, []string{"van-1"}); result != nil || !errors.Is(err, failure) || fixture.calls != 1 {
			t.Fatal("transport error or request count changed")
		}
	}
}

func ExampleV5Service_BulkActivate() {
	// Install the in-memory transport before calling the method. For account
	// requests, configure NewV5Service with the account API key instead.
	service, _ := newBulkFixture("https://example.invalid", "activate", []string{"van-1", "van-2"}, `{}`)
	response, err := service.BulkActivate([]string{"van-1", "van-2"})
	if err != nil {
		fmt.Println("Activation failed:", err)
		return
	}
	// Acceptance does not mean the vehicles have finished changing state.
	fmt.Println("Accepted:", response.StatusCode)
	// Output: Accepted: 202
}

func ExampleV5Service_BulkDeactivate() {
	service, _ := newBulkFixture("https://example.invalid", "deactivate", []string{"van-1"}, `{}`)
	response, err := service.BulkDeactivate([]string{"van-1"})
	if err != nil {
		fmt.Println("Deactivation failed:", err)
		return
	}
	fmt.Println("Accepted:", response.StatusCode)
	// Output: Accepted: 202
}

func ExampleV5Service_BulkDelete() {
	service, _ := newBulkFixture("https://example.invalid", "delete", []string{"van-1"}, `{}`)
	response, err := service.BulkDelete([]string{"van-1"})
	if err != nil {
		fmt.Println("Deletion failed:", err)
		return
	}
	fmt.Println("Accepted:", response.StatusCode)
	// Output: Accepted: 202
}

func ExampleV5Service_BulkRestore() {
	service, _ := newBulkFixture("https://example.invalid", "restore", []string{"van-1"}, `{}`)
	response, err := service.BulkRestore([]string{"van-1"})
	if err != nil {
		fmt.Println("Restoration failed:", err)
		return
	}
	fmt.Println("Accepted:", response.StatusCode)
	// Output: Accepted: 202
}
