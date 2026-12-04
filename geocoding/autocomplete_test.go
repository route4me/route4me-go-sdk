package geocoding

import (
	"context"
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
)

type autocompleteBody struct {
	io.Reader
	closed int
}

func (body *autocompleteBody) Close() error { body.closed++; return nil }

type autocompleteFixture struct {
	host, path string
	query      url.Values
	calls      int
	status     int
	body       *autocompleteBody
	failure    error
}

// All data is synthetic. This transport cannot delegate to a network transport.
func (fixture *autocompleteFixture) RoundTrip(request *http.Request) (*http.Response, error) {
	fixture.calls++
	if request.Body != nil {
		request.Body.Close()
	}
	if fixture.calls != 1 || request.Method != http.MethodGet || request.URL.Scheme != "https" || request.URL.Host != fixture.host || request.URL.EscapedPath() != fixture.path || !reflect.DeepEqual(request.URL.Query(), fixture.query) || request.Body != nil || request.ContentLength != 0 || request.GetBody != nil || request.Header.Get("Content-Type") != "" || request.Header.Get("Accept") != "application/json" {
		return nil, errors.New("unexpected synthetic autocomplete request")
	}
	if fixture.failure != nil {
		return nil, fixture.failure
	}
	return &http.Response{StatusCode: fixture.status, Body: fixture.body, Header: http.Header{"Location": {"https://example.invalid/never-follow"}}, Request: request}, nil
}

func newAutocompleteFixture(base, address string, includeAB, includeOrders bool, response string) (*Service, *autocompleteFixture) {
	const key = "synthetic +&? key"
	service := NewService(key)
	host, path := "api.route4me.com", "/autocomplete.php"
	if base != "" {
		service = NewServiceWithOptions(key, 13*time.Second, base)
		host, path = "example.invalid", "/prefix/autocomplete.php"
	}
	fixture := &autocompleteFixture{
		host: host, path: path, status: http.StatusOK,
		query: url.Values{"api_key": {key}, "address": {address}, "include_ab": {strconv.FormatBool(includeAB)}, "include_orders": {strconv.FormatBool(includeOrders)}},
		body:  &autocompleteBody{Reader: strings.NewReader(response)},
	}
	service.Client.Client.Transport = fixture
	return service, fixture
}

func TestAutocompleteRequests(t *testing.T) {
	for _, base := range []string{"", "https://example.invalid/prefix"} {
		for _, address := range []string{"", "  Example Lane  ", "雪 + & ? # % /\r\nSecond line"} {
			for _, includeAB := range []bool{false, true} {
				for _, includeOrders := range []bool{false, true} {
					service, fixture := newAutocompleteFixture(base, address, includeAB, includeOrders, `[]`)
					client, timeout := service.Client.Client, service.Client.Client.Timeout
					redirects := 0
					client.CheckRedirect = func(*http.Request, []*http.Request) error { redirects++; return nil }
					results, err := service.Autocomplete(address, includeAB, includeOrders)
					if err != nil || results == nil || len(results) != 0 || fixture.calls != 1 || fixture.body.closed != 1 {
						t.Fatalf("autocomplete request failed: %v", err)
					}
					if service.Client.Client != client || client.Transport != fixture || client.Timeout != timeout || redirects != 0 {
						t.Fatal("configured HTTP client changed")
					}
					_ = client.CheckRedirect(nil, nil)
					if redirects != 1 {
						t.Fatal("caller redirect policy changed")
					}
				}
			}
		}
	}
}

func TestAutocompleteResponses(t *testing.T) {
	const response = `[{"key":"synthetic","name":"Example Lane","bbox":[{"lat":0,"lng":1.25}],"coordinates":{"lat":1.234567890123456789,"lng":0},"confidence":"high","type":"Address","countryRegion":"Example","alias":"","address_book_id":9007199254740993,"memberFullName":null,"curbside_coordinates":{"lat":0,"lng":0},"future":{"enabled":false}},{"name":"Second result","address_book_id":null}]`
	service, fixture := newAutocompleteFixture("", "Example", false, false, response)
	results, err := service.Autocomplete("Example", false, false)
	if err != nil || len(results) != 2 || fixture.body.closed != 1 {
		t.Fatalf("autocomplete response: %v", err)
	}
	for field, want := range map[string]string{
		"name": `"Example Lane"`, "bbox": `[{"lat":0,"lng":1.25}]`,
		"coordinates":     `{"lat":1.234567890123456789,"lng":0}`,
		"address_book_id": `9007199254740993`, "memberFullName": `null`,
		"curbside_coordinates": `{"lat":0,"lng":0}`, "future": `{"enabled":false}`,
	} {
		if string(results[0][field]) != want {
			t.Errorf("field %s changed", field)
		}
	}
	if string(results[1]["name"]) != `"Second result"` || string(results[1]["address_book_id"]) != "null" {
		t.Fatal("result order or null field changed")
	}
	for _, body := range []string{"[]", "null", "[null,{}]"} {
		service, fixture = newAutocompleteFixture("", "", true, false, body)
		results, err = service.Autocomplete("", true, false)
		if err != nil || fixture.body.closed != 1 || (body == "null") != (results == nil) {
			t.Fatal("empty or null result convention changed")
		}
		if body == "[null,{}]" && (len(results) != 2 || results[0] != nil || results[1] == nil) {
			t.Fatal("empty result entries changed")
		}
	}
	for _, body := range []string{"", "{", "{}", "1", "true", `"scalar"`, "[] trailing", "[1]", "[true]", "[\"string\"]", "\u00a0[]"} {
		service, fixture = newAutocompleteFixture("", "", false, false, body)
		if results, err = service.Autocomplete("", false, false); err == nil || results != nil || fixture.body.closed != 1 {
			t.Fatal("malformed autocomplete response accepted")
		}
	}
}

type autocompleteReadError struct{}

func (autocompleteReadError) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestAutocompleteErrors(t *testing.T) {
	for _, status := range []int{201, 204, 301, 302, 307, 308, 400, 429, 500} {
		service, fixture := newAutocompleteFixture("", "Example", true, true, "synthetic failure body")
		fixture.status = status
		redirects := 0
		service.Client.Client.CheckRedirect = func(*http.Request, []*http.Request) error { redirects++; return nil }
		results, err := service.Autocomplete("Example", true, true)
		var failure *HTTPError
		if results != nil || !errors.Is(err, route4me.InvalidStatusCode) || !errors.As(err, &failure) || failure.StatusCode != status || string(failure.Body) != "synthetic failure body" || strings.Contains(err.Error(), "synthetic") || fixture.calls != 1 || fixture.body.closed != 1 || redirects != 0 {
			t.Fatal("HTTP error or redirect refusal changed")
		}
	}
	for _, status := range []int{200, 500} {
		service, fixture := newAutocompleteFixture("", "", false, false, "[")
		fixture.status = status
		fixture.body.Reader = io.MultiReader(fixture.body.Reader, autocompleteReadError{})
		results, err := service.Autocomplete("", false, false)
		if results != nil || !errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, route4me.InvalidStatusCode) || fixture.body.closed != 1 || fixture.calls != 1 {
			t.Fatal("response read error precedence changed")
		}
	}
	service, fixture := newAutocompleteFixture("", "", false, false, "")
	fixture.failure = context.DeadlineExceeded
	results, err := service.Autocomplete("", false, false)
	var timeout interface{ Timeout() bool }
	if results != nil || !errors.Is(err, context.DeadlineExceeded) || !errors.As(err, &timeout) || !timeout.Timeout() || fixture.calls != 1 || strings.Contains(err.Error(), "api_key") || strings.Contains(err.Error(), "synthetic") {
		t.Fatal("safe transport error changed")
	}
	service, fixture = newAutocompleteFixture("", "", false, false, "")
	service.Client.BaseURL = ":private-invalid"
	if _, err := service.Autocomplete("", false, false); err == nil || strings.Contains(err.Error(), "private") || fixture.calls != 0 {
		t.Fatal("invalid URL was sent or rendered")
	}
}

func ExampleService_Autocomplete() {
	service, _ := newAutocompleteFixture("", "Example", true, false, `[{"name":"Example Lane","address_book_id":9007199254740993}]`)
	results, err := service.Autocomplete("Example", true, false)
	if err != nil {
		fmt.Println(err)
		return
	}
	var name string
	if err := json.Unmarshal(results[0]["name"], &name); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(name)
	fmt.Println("Address book ID:", string(results[0]["address_book_id"]))
	// Output:
	// Example Lane
	// Address book ID: 9007199254740993
}
