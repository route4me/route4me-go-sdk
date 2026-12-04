package routing_test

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
	"github.com/route4me/route4me-go-sdk/routing"
)

// All requests, including those using the default host, terminate in memory.
func routeExportFixture(baseURL, routeID, expectedBody string, status int, response []byte) (*routing.V5Service, *int, *routeStatusBody, http.Header) {
	const apiKey = "synthetic-export-key"
	service := routing.NewV5Service(apiKey)
	if baseURL == "" {
		baseURL = "https://wh.route4me.com/modules"
	} else {
		service = routing.NewV5ServiceWithOptions(apiKey, 7*time.Second, baseURL)
	}
	expected, err := url.Parse(baseURL)
	if err != nil {
		panic(err)
	}
	calls := 0
	body := &routeStatusBody{Reader: bytes.NewReader(response)}
	headers := http.Header{"Content-Type": {"text/csv; charset=utf-8"}, "Content-Disposition": {`attachment; filename="route.csv"`}, "X-Export": {"one", "two"}}
	service.Client.Client.Transport = calendarTransport(func(request *http.Request) (*http.Response, error) {
		calls++
		if calls != 1 || request.Method != http.MethodPost || request.URL.Scheme != expected.Scheme || request.URL.Host != expected.Host ||
			request.URL.EscapedPath() != expected.EscapedPath()+"/api/v5.0/route-export/"+url.PathEscape(routeID)+"/export" || request.URL.RawQuery != "" || request.URL.Fragment != "" ||
			request.Header.Get("Authorization") != "Bearer "+apiKey || request.Header.Get("Content-Type") != "application/json" || request.Header.Get("Accept") != "application/json, */*;q=0.8" || request.Body == nil {
			return nil, errors.New("unexpected export request")
		}
		defer request.Body.Close()
		sent, err := io.ReadAll(request.Body)
		if err != nil || strings.TrimSpace(string(sent)) != expectedBody {
			return nil, errors.New("unexpected export body")
		}
		return &http.Response{StatusCode: status, Body: body, Header: headers}, nil
	})
	return service, &calls, body, headers
}

func TestV5RouteExportRequests(t *testing.T) {
	for _, baseURL := range []string{"", "https://example.invalid/custom/modules"} {
		for _, options := range []*routing.RouteExportOptions{nil, {}} {
			service, calls, body, _ := routeExportFixture(baseURL, "route /?&#%+é", `{"format":"csv","all_custom_fields":true}`, 200, []byte("csv\r\n"))
			client := service.Client.Client
			client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
			redirect := reflect.ValueOf(client.CheckRedirect).Pointer()
			result, err := service.ExportRoute("route /?&#%+é", options)
			if err != nil || result == nil || string(result.Body) != "csv\r\n" || *calls != 1 || !body.closed {
				t.Fatalf("default request failed: %v", err)
			}
			wantTimeout := route4me.DefaultTimeout
			if baseURL != "" {
				wantTimeout = 7 * time.Second
			}
			if service.Client.Client != client || client.Timeout != wantTimeout || reflect.ValueOf(client.CheckRedirect).Pointer() != redirect {
				t.Fatal("configured HTTP client changed")
			}
		}
	}
	falseFlag := false
	options := &routing.RouteExportOptions{Format: "xml", AllCustomFields: &falseFlag, Columns: []string{"Last", "First", "Last", "custom +& field", ""}}
	before, _ := json.Marshal(options)
	service, calls, _, _ := routeExportFixture("", "route", `{"format":"xml","all_custom_fields":false,"columns":["Last","First","Last","custom +\u0026 field",""]}`, 200, []byte("<route/>"))
	if _, err := service.ExportRoute("route", options); err != nil || *calls != 1 {
		t.Fatalf("selected columns failed: %v", err)
	}
	after, _ := json.Marshal(options)
	if !bytes.Equal(before, after) {
		t.Fatal("caller options changed")
	}
	service, _, _, _ = routeExportFixture("", "route", `{"format":"future-format","all_custom_fields":true,"columns":[]}`, 200, nil)
	if _, err := service.ExportRoute("route", &routing.RouteExportOptions{Format: "future-format", Columns: []string{}}); err != nil {
		t.Fatalf("empty columns or caller format changed: %v", err)
	}
}

func TestV5RouteExportResponses(t *testing.T) {
	for _, content := range [][]byte{nil, []byte("A,B\r\n\"a,b\",é\r\n"), []byte("<route><name>test</name></route>"), []byte("<html>export</html>"), []byte(`{"id":9007199254740993}`), {0, 255, 1, 128, 13, 10}} {
		service, calls, body, headers := routeExportFixture("", "route", `{"format":"csv","all_custom_fields":true}`, 200, content)
		result, err := service.ExportRoute("route", nil)
		if err != nil || result == nil || result.StatusCode != 200 || !bytes.Equal(result.Body, content) || *calls != 1 || !body.closed || !reflect.DeepEqual(result.Headers, headers) {
			t.Fatalf("raw export changed: %v", err)
		}
		result.Headers["X-Export"][0] = "changed"
		if headers["X-Export"][0] != "one" {
			t.Fatal("response headers share backing storage")
		}
	}
}

type routeExportFailureReader struct{ err error }

func (reader routeExportFailureReader) Read([]byte) (int, error) { return 0, reader.err }

type routeExportTimeout struct{}

func (routeExportTimeout) Error() string { return "synthetic-export-key" }
func (routeExportTimeout) Timeout() bool { return true }

func TestV5RouteExportErrors(t *testing.T) {
	for _, status := range []int{202, 204, 303, 400, 406, 500} {
		service, calls, body, _ := routeExportFixture("", "route", `{"format":"csv","all_custom_fields":true}`, status, []byte("not a file: synthetic-export-key"))
		result, err := service.ExportRoute("route", nil)
		var statusErr *routing.RouteExportHTTPError
		if !errors.Is(err, route4me.InvalidStatusCode) || !errors.As(err, &statusErr) || statusErr.StatusCode != status || result == nil || result.StatusCode != status || string(result.Body) != "not a file: synthetic-export-key" || *calls != 1 || !body.closed || strings.Contains(err.Error(), "synthetic-export-key") {
			t.Fatalf("status %d not preserved safely: %v", status, err)
		}
	}
	readErr := errors.New("synthetic-export-key")
	for _, status := range []int{200, 406} {
		service, _, body, _ := routeExportFixture("", "route", `{"format":"csv","all_custom_fields":true}`, status, nil)
		body.Reader = io.MultiReader(strings.NewReader("partial"), routeExportFailureReader{readErr})
		result, err := service.ExportRoute("route", nil)
		if !errors.Is(err, readErr) || errors.Is(err, route4me.InvalidStatusCode) || result == nil || string(result.Body) != "partial" || result.StatusCode != status || !body.closed || strings.Contains(err.Error(), "synthetic-export-key") {
			t.Fatalf("read error not preserved: %v", err)
		}
	}
	service := routing.NewV5Service("synthetic-export-key")
	calls := 0
	transportErr := routeExportTimeout{}
	service.Client.Client.Transport = calendarTransport(func(*http.Request) (*http.Response, error) {
		calls++
		return nil, transportErr
	})
	result, err := service.ExportRoute("route", nil)
	var timeout interface{ Timeout() bool }
	if result != nil || !errors.Is(err, transportErr) || !errors.As(err, &timeout) || !timeout.Timeout() || calls != 1 || strings.Contains(err.Error(), "synthetic-export-key") {
		t.Fatalf("transport error not preserved: %v", err)
	}
	for _, routeID := range []string{"", ".", ".."} {
		if result, err := service.ExportRoute(routeID, nil); err == nil || result != nil || calls != 1 {
			t.Fatal("invalid route ID sent a request")
		}
	}
	service.Client.BaseURL = ":invalid-synthetic-export-key"
	if result, err := service.ExportRoute("route", nil); err == nil || result != nil || calls != 1 || strings.Contains(err.Error(), "synthetic-export-key") {
		t.Fatal("invalid URL sent a request or exposed its value")
	}
}

func ExampleV5Service_ExportRoute() {
	service := routing.NewV5Service("synthetic-export-key")
	service.Client.Client.Transport = calendarTransport(func(request *http.Request) (*http.Response, error) {
		defer request.Body.Close()
		body, err := io.ReadAll(request.Body)
		if err != nil || request.Method != http.MethodPost || request.URL.String() != "https://wh.route4me.com/modules/api/v5.0/route-export/example-route/export" || request.Header.Get("Authorization") != "Bearer synthetic-export-key" ||
			strings.TrimSpace(string(body)) != `{"format":"csv","all_custom_fields":false,"columns":["Route_ID","Route_Name"]}` {
			return nil, errors.New("unexpected example request")
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/csv"}}, Body: io.NopCloser(strings.NewReader("Route_ID,Route_Name\r\nexample-route,Delivery\r\n"))}, nil
	})
	includeAll := false
	result, err := service.ExportRoute("example-route", &routing.RouteExportOptions{Format: "csv", AllCustomFields: &includeAll, Columns: []string{"Route_ID", "Route_Name"}})
	if err != nil {
		panic(err)
	}
	fmt.Println(result.Headers.Get("Content-Type"))
	fmt.Printf("%q\n", result.Body)
	// Output:
	// text/csv
	// "Route_ID,Route_Name\r\nexample-route,Delivery\r\n"
}
