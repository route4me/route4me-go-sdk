package stops_test

import (
	"bytes"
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
	"github.com/route4me/route4me-go-sdk/stops"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (transport transportFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

type responseBody struct {
	io.Reader
	closed bool
}

func (body *responseBody) Close() error { body.closed = true; return nil }

type fixture struct {
	calls   int
	request *http.Request
	body    *responseBody
	header  http.Header
}

// Every request terminates here, including requests using the published host.
func newFixture(baseURL, payload, response string, status int) (*stops.Service, *fixture) {
	const apiKey = "synthetic +&? key"
	service := stops.NewService(apiKey)
	if baseURL == "" {
		baseURL = "https://oa.route4me.com"
	} else {
		service = stops.NewServiceWithOptions(apiKey, 9*time.Second, baseURL)
	}
	expected, err := url.Parse(baseURL)
	if err != nil {
		panic(err)
	}
	fixture := &fixture{body: &responseBody{Reader: strings.NewReader(response)}, header: http.Header{"Content-Type": {"application/json"}, "X-Result": {"one", "two"}}}
	service.Client.Client.Transport = transportFunc(func(request *http.Request) (*http.Response, error) {
		fixture.calls++
		fixture.request = request
		if fixture.calls != 1 || request.Method != http.MethodPost || request.URL.Scheme != expected.Scheme || request.URL.Host != expected.Host || request.URL.EscapedPath() != expected.EscapedPath()+"/api/v1/stops/detect" ||
			!reflect.DeepEqual(request.URL.Query(), url.Values{"api_key": {apiKey}}) || request.Header.Get("Content-Type") != "application/json" || request.Header.Get("Accept") != "application/json" || request.Header.Get("Authorization") != "" || request.Header.Get("x-auth-token") != "" || request.Body == nil {
			return nil, errors.New("unexpected stop-detection request")
		}
		defer request.Body.Close()
		body, err := io.ReadAll(request.Body)
		if err != nil || string(body) != payload {
			return nil, errors.New("unexpected stop-detection body")
		}
		return &http.Response{StatusCode: status, Body: fixture.body, Header: fixture.header}, nil
	})
	return service, fixture
}

func TestStopDetectionRequests(t *testing.T) {
	for _, baseURL := range []string{"", "https://example.invalid/custom"} {
		for _, payload := range []string{`{}`, `{"vehicle_median_int":0,"trace":[],"max_distance":0}`, " {\"vehicle_median_int\":1,\"trace\":[[-0.000000000000000123,1.234567890123456789,9007199254740993,0],[0,0,0,0]],\"max_distance\":2} \n"} {
			service, fixture := newFixture(baseURL, payload, `{"stops":[]}`, 200)
			client, transport, timeout := service.Client.Client, service.Client.Client.Transport, service.Client.Client.Timeout
			params := json.RawMessage(payload)
			result, err := service.Detect(params)
			if err != nil || result == nil || result.StatusCode != 200 || string(result.Body) != `{"stops":[]}` || fixture.calls != 1 || !fixture.body.closed || string(params) != payload {
				t.Fatalf("request failed: %v", err)
			}
			if service.Client.Client != client || client.Timeout != timeout || reflect.ValueOf(client.Transport).Pointer() != reflect.ValueOf(transport).Pointer() {
				t.Fatal("configured HTTP client changed")
			}
			params[0] = '!'
			retained, err := fixture.request.GetBody()
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(retained)
			retained.Close()
			if err != nil || string(body) != payload {
				t.Fatal("request body shares caller storage")
			}
		}
	}
}

func TestStopDetectionResponses(t *testing.T) {
	const response = `{"stops":[{"index":9007199254740993,"point":[1.2300,-0.000000000000000123],"timestamp":9007199254740993,"timestamp_next":9007199254740994,"stop_duration":0}],"future":{"enabled":false}}`
	for _, status := range []int{200, 201, 202, 204} {
		for _, body := range []string{response, `{"stops":[]}`, `{"stops":null}`, "", "non-JSON"} {
			service, fixture := newFixture("", `{}`, body, status)
			result, err := service.Detect(json.RawMessage(`{}`))
			if err != nil || result == nil || result.StatusCode != status || string(result.Body) != body || !reflect.DeepEqual(result.Header, fixture.header) || !fixture.body.closed {
				t.Fatalf("HTTP response changed: %v", err)
			}
			result.Header["X-Result"][0] = "changed"
			if fixture.header["X-Result"][0] != "one" {
				t.Fatal("response headers share storage")
			}
		}
	}
}

type failureReader struct{ err error }

func (reader failureReader) Read([]byte) (int, error) { return 0, reader.err }

type timeoutError struct{}

func (timeoutError) Error() string { return "synthetic-secret" }
func (timeoutError) Timeout() bool { return true }

func TestStopDetectionErrors(t *testing.T) {
	for _, status := range []int{400, 403, 500} {
		service, fixture := newFixture("", `{}`, `{"errors":["synthetic-secret"]}`, status)
		result, err := service.Detect(json.RawMessage(`{}`))
		if !errors.Is(err, route4me.InvalidStatusCode) || result == nil || result.StatusCode != status || string(result.Body) != `{"errors":["synthetic-secret"]}` || fixture.calls != 1 || !fixture.body.closed || strings.Contains(err.Error(), "synthetic-secret") {
			t.Fatalf("HTTP error changed: %v", err)
		}
	}
	readErr := errors.New("synthetic-secret")
	for _, status := range []int{200, 500} {
		service, fixture := newFixture("", `{}`, "partial", status)
		fixture.body.Reader = io.MultiReader(fixture.body.Reader, failureReader{readErr})
		result, err := service.Detect(json.RawMessage(`{}`))
		if !errors.Is(err, readErr) || result == nil || result.StatusCode != status || string(result.Body) != "partial" || !fixture.body.closed || strings.Contains(err.Error(), "synthetic-secret") {
			t.Fatalf("read error changed: %v", err)
		}
	}
	service := stops.NewService("synthetic-secret")
	calls := 0
	service.Client.Client.Transport = transportFunc(func(*http.Request) (*http.Response, error) {
		calls++
		return nil, timeoutError{}
	})
	result, err := service.Detect(json.RawMessage(`{}`))
	var timeout interface{ Timeout() bool }
	if result != nil || !errors.Is(err, timeoutError{}) || !errors.As(err, &timeout) || !timeout.Timeout() || calls != 1 || strings.Contains(err.Error(), "synthetic-secret") {
		t.Fatalf("transport failure changed: %v", err)
	}
	for _, params := range []json.RawMessage{nil, {}, []byte(`null`), []byte(`[]`), []byte(`true`), []byte(`{`), []byte(`{} {}`), []byte("\u00a0{}\u00a0")} {
		if result, err := service.Detect(params); result != nil || err == nil || calls != 1 {
			t.Fatal("invalid input sent a request")
		}
	}
	service.Client.APIKey = ""
	if result, err := service.Detect(json.RawMessage(`{}`)); result != nil || err == nil || calls != 1 {
		t.Fatal("missing API key sent a request")
	}
	service.Client.APIKey = "synthetic-secret"
	service.Client.BaseURL = ":invalid-synthetic-secret"
	if result, err := service.Detect(json.RawMessage(`{}`)); result != nil || err == nil || calls != 1 || strings.Contains(err.Error(), "synthetic-secret") {
		t.Fatal("invalid URL sent a request or exposed its value")
	}
}

func TestStopDetectionRedirects(t *testing.T) {
	for _, status := range []int{302, 307, 308} {
		service, fixture := newFixture("https://example.invalid/custom", `{}`, "redirect", status)
		fixture.header.Set("Location", "https://example.invalid/replay")
		client := service.Client.Client
		redirectCalls := 0
		client.CheckRedirect = func(*http.Request, []*http.Request) error { redirectCalls++; return nil }
		redirectPolicy := reflect.ValueOf(client.CheckRedirect).Pointer()
		result, err := service.Detect(json.RawMessage(`{}`))
		if !errors.Is(err, route4me.InvalidStatusCode) || result == nil || result.StatusCode != status || fixture.calls != 1 || !fixture.body.closed || redirectCalls != 0 || client != service.Client.Client || client.Timeout != 9*time.Second || reflect.ValueOf(client.CheckRedirect).Pointer() != redirectPolicy {
			t.Fatalf("redirect replayed a request or changed the client: %v", err)
		}
	}
}

func ExampleService_Detect() {
	const payload = `{"vehicle_median_int":1,"trace":[[0,0,1,0],[0,0,2,0]],"max_distance":1}`
	service, _ := newFixture("", payload, `{"stops":[{"index":0,"point":[0,0],"timestamp":1,"timestamp_next":2,"stop_duration":1}]}`, 200)
	// newFixture uses the public constructor and installs an in-memory transport.
	// Decode only the result fields needed by the application.
	response, err := service.Detect(json.RawMessage(payload))
	if err != nil {
		panic(err)
	}
	var result struct {
		Stops []struct {
			Index json.Number `json:"index"`
		} `json:"stops"`
	}
	if err := json.NewDecoder(bytes.NewReader(response.Body)).Decode(&result); err != nil {
		panic(err)
	}
	fmt.Println(response.StatusCode, len(result.Stops), result.Stops[0].Index)
	// Output: 200 1 0
}
