package routing_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/routing"
)

type webRouteListBody struct {
	io.Reader
	closed int
}

func (body *webRouteListBody) Close() error { body.closed++; return nil }

type webRouteListFixture struct {
	host, path string
	query      url.Values
	calls      int
	status     int
	body       *webRouteListBody
	headers    http.Header
	failure    error
}

// The synthetic transport never delegates to the network, including redirects.
func (fixture *webRouteListFixture) RoundTrip(request *http.Request) (*http.Response, error) {
	fixture.calls++
	if request.Body != nil {
		request.Body.Close()
	}
	if fixture.calls != 1 || request.Method != http.MethodGet || request.URL.Scheme != "https" || request.URL.Host != fixture.host || request.URL.EscapedPath() != fixture.path || !reflect.DeepEqual(request.URL.Query(), fixture.query) || request.Body != nil || request.ContentLength != 0 || request.GetBody != nil || request.Header.Get("Content-Type") != "" || request.Header.Get("Accept") != "" || request.Header.Get("Authorization") != "" {
		return nil, errors.New("unexpected synthetic web route-list request")
	}
	if fixture.failure != nil {
		return nil, fixture.failure
	}
	return &http.Response{StatusCode: fixture.status, Body: fixture.body, Header: fixture.headers, Request: request}, nil
}

func newWebRouteListFixture(base, limit, offset, response string) (*routing.V5Service, *webRouteListFixture) {
	const key = "synthetic +&? key"
	service := routing.NewV5Service(key)
	host, path := "wh.route4me.com", "/modules/webapi/v5.0/routes"
	if base != "" {
		service = routing.NewV5ServiceWithOptions(key, 13*time.Second, base)
		host, path = "example.invalid", "/prefix/webapi/v5.0/routes"
	}
	fixture := &webRouteListFixture{
		host: host, path: path, status: http.StatusOK,
		query:   url.Values{"api_key": {key}, "limit": {limit}, "offset": {offset}},
		body:    &webRouteListBody{Reader: strings.NewReader(response)},
		headers: http.Header{"X-Synthetic": {"original"}, "Location": {"https://example.invalid/never-follow"}},
	}
	service.Client.Client.Transport = fixture
	return service, fixture
}

func TestWebRouteListRequests(t *testing.T) {
	for _, base := range []string{"", "https://example.invalid/prefix"} {
		for _, values := range []struct {
			limit, offset         uint64
			wantLimit, wantOffset string
		}{
			{0, 0, "0", "0"},
			{2, 7, "2", "7"},
			{9007199254740993, 18446744073709551615, "9007199254740993", "18446744073709551615"},
		} {
			service, fixture := newWebRouteListFixture(base, values.wantLimit, values.wantOffset, `{"data":[],"links":{"next":"https://example.invalid/next-page"},"meta":{"total":100}}`)
			client, timeout := service.Client.Client, service.Client.Client.Timeout
			jar, _ := cookiejar.New(nil)
			client.Jar = jar
			redirects := 0
			client.CheckRedirect = func(*http.Request, []*http.Request) error { redirects++; return nil }
			page, err := service.GetWebRoutes(values.limit, values.offset)
			if err != nil || page == nil || page.Data == nil || len(page.Data) != 0 || fixture.calls != 1 || fixture.body.closed != 1 {
				t.Fatalf("web route-list request failed: %v", err)
			}
			if service.Client.Client != client || client.Transport != fixture || client.Timeout != timeout || client.Jar != jar || redirects != 0 {
				t.Fatal("configured HTTP client changed")
			}
			_ = client.CheckRedirect(nil, nil)
			if redirects != 1 {
				t.Fatal("caller redirect policy changed")
			}
		}
	}
}

func TestWebRouteListResponses(t *testing.T) {
	const first = `{"route_id":"synthetic-first","member_id":9007199254740993,"addresses":[{"lat":1.234567890123456789,"custom_fields":{"flag":false}}]}`
	const second = `{"route_id":"synthetic-second","route_path":{"points":[[0,0]]}}`
	const links = `{"first":"synthetic-first-page","last":"synthetic-last-page","prev":null,"next":"synthetic-next-page","future":false}`
	const meta = `{"current_page":2,"from":7,"last_page":3,"path":"synthetic-path","per_page":2,"to":8,"total":18446744073709551616,"future":{"precise":0.1234567890123456789}}`
	const body = `{"data":[` + first + `,` + second + `],"links":` + links + `,"meta":` + meta + `,"unknown":{"retain":true}}`
	service, fixture := newWebRouteListFixture("", "2", "7", body)
	page, err := service.GetWebRoutes(2, 7)
	if err != nil || page == nil || len(page.Data) != 2 || string(page.Data[0]) != first || string(page.Data[1]) != second || string(page.Links) != links || string(page.Meta) != meta || string(page.Raw) != body || fixture.calls != 1 || fixture.body.closed != 1 {
		t.Fatalf("page order, precision or fields changed: %v", err)
	}
	page.Raw[0] = ' '
	if string(page.Data[0]) != first || string(page.Meta) != meta {
		t.Fatal("decoded fields alias mutable raw bytes")
	}
	for _, body := range []string{`{"data":[]}`, `{"data":null}`, `{}`} {
		service, fixture = newWebRouteListFixture("", "0", "0", body)
		page, err = service.GetWebRoutes(0, 0)
		if err != nil || page == nil || len(page.Data) != 0 || (body == `{"data":[]}`) != (page.Data != nil) || string(page.Raw) != body || fixture.body.closed != 1 {
			t.Fatal("empty page convention changed")
		}
	}
}

type webRouteListReadError struct{}

func (webRouteListReadError) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestWebRouteListErrors(t *testing.T) {
	for _, status := range []int{201, 204, 301, 302, 307, 308, 400, 429, 500} {
		service, fixture := newWebRouteListFixture("", "1", "0", "synthetic response values")
		fixture.status = status
		page, err := service.GetWebRoutes(1, 0)
		var failure *routing.WebRouteListHTTPError
		if page != nil || !errors.Is(err, route4me.InvalidStatusCode) || !errors.As(err, &failure) || failure.StatusCode != status || string(failure.Body) != "synthetic response values" || failure.Header.Get("X-Synthetic") != "original" || strings.Contains(err.Error(), "synthetic") || fixture.calls != 1 || fixture.body.closed != 1 {
			t.Fatal("HTTP status/body or redirect refusal changed")
		}
		fixture.headers.Set("X-Synthetic", "changed")
		if failure.Header.Get("X-Synthetic") != "original" {
			t.Fatal("HTTP error headers alias transport headers")
		}
	}
	for _, status := range []int{200, 500} {
		service, fixture := newWebRouteListFixture("", "1", "0", "{")
		fixture.status = status
		fixture.body.Reader = io.MultiReader(fixture.body.Reader, webRouteListReadError{})
		page, err := service.GetWebRoutes(1, 0)
		if page != nil || !errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, route4me.InvalidStatusCode) || fixture.calls != 1 || fixture.body.closed != 1 {
			t.Fatal("read error precedence changed")
		}
	}
	for _, body := range []string{"", "{", "null", "[]", "1", `"private value"`, "{} trailing", `{"data":{}}`, `{"data":1}`} {
		service, fixture := newWebRouteListFixture("", "1", "0", body)
		page, err := service.GetWebRoutes(1, 0)
		if page != nil || err == nil || strings.Contains(err.Error(), "private") || fixture.body.closed != 1 {
			t.Fatal("malformed page accepted or exposed")
		}
	}
	service, fixture := newWebRouteListFixture("", "1", "0", "")
	fixture.failure = context.DeadlineExceeded
	page, err := service.GetWebRoutes(1, 0)
	var timeout interface{ Timeout() bool }
	if page != nil || !errors.Is(err, context.DeadlineExceeded) || !errors.As(err, &timeout) || !timeout.Timeout() || fixture.calls != 1 || strings.Contains(err.Error(), "api_key") || strings.Contains(err.Error(), "synthetic") {
		t.Fatal("safe transport error changed")
	}
	service, fixture = newWebRouteListFixture("", "1", "0", "")
	service.Client.BaseURL = ":private-invalid"
	if _, err := service.GetWebRoutes(1, 0); err == nil || strings.Contains(err.Error(), "private") || fixture.calls != 0 {
		t.Fatal("invalid URL was sent or rendered")
	}
}

func ExampleV5Service_GetWebRoutes() {
	service, _ := newWebRouteListFixture("", "2", "7", `{"data":[{"route_id":"synthetic-route"}],"links":{"next":null},"meta":{"total":1}}`)
	page, err := service.GetWebRoutes(2, 7)
	if err != nil {
		fmt.Println(err)
		return
	}
	var route struct {
		ID string `json:"route_id"`
	}
	if err := json.Unmarshal(page.Data[0], &route); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(route.ID)
	fmt.Println(string(page.Meta))
	// Output:
	// synthetic-route
	// {"total":1}
}
