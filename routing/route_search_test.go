package routing_test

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

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/routing"
)

const (
	filterPath = "/api/v5.1/routes"
	tablePath  = "/api/v5.0/routes/fallback/datatable"
)

func routeSearchFixture(path string, query json.RawMessage, status int, response string) (*routing.V5Service, *routeStatusBody, *int) {
	service := routing.NewV5ServiceWithOptions("synthetic +&", 0, "https://example.invalid/custom/modules")
	body := &routeStatusBody{Reader: strings.NewReader(response)}
	want := string(query)
	calls := 0
	service.Client.Client.Transport = calendarTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		if calls != 1 || req.Method != http.MethodPost || req.URL.Scheme != "https" || req.URL.Host != "example.invalid" || req.URL.EscapedPath() != "/custom/modules"+path ||
			!reflect.DeepEqual(req.URL.Query(), url.Values{"api_key": {"synthetic +&"}}) || req.Header.Get("Content-Type") != "application/json" || req.Header.Get("Accept") != "application/json" || req.Body == nil {
			return nil, errors.New("unexpected route search request")
		}
		defer req.Body.Close()
		// Reuse the caller's buffer before reading the HTTP body.
		if len(query) > 0 {
			query[0] = '!'
		}
		got, err := io.ReadAll(req.Body)
		if err != nil || string(got) != want {
			return nil, errors.New("route search payload changed")
		}
		return &http.Response{StatusCode: status, Body: body, Header: http.Header{"Location": {"https://elsewhere.invalid"}}, Request: req}, nil
	})
	return service, body, &calls
}

func TestRouteSearchPages(t *testing.T) {
	const response = ` {"data":[{"route_id":"a","member_id":9007199254740993},{"route_id":"a"}],"links":{"next":"opaque"},"meta":{"total":20},"future":null} `
	query := json.RawMessage(` {"filters":{"created_date":["2030-01-01","2030-01-02"],"approved_to_execute":false,"member_id":9007199254740993},"search_query":"","page":0,"per_page":20,"order_by":[["created_date","desc"]],"timezone":null} `)
	service, body, calls := routeSearchFixture(filterPath, query, 200, response)
	page, err := service.GetRoutesByFilter(query)
	if err != nil || page == nil || len(page.Data) != 2 || string(page.Data[0]) != `{"route_id":"a","member_id":9007199254740993}` || string(page.Data[1]) != `{"route_id":"a"}` ||
		string(page.Links) != `{"next":"opaque"}` || string(page.Meta) != `{"total":20}` || string(page.Raw) != response || *calls != 1 || !body.closed {
		t.Fatalf("filtered route page: %v, %v", page, err)
	}

	const tableResponse = ` {"data":[],"future":{"n":0.123456789012345678901}} `
	query = json.RawMessage(`{"query":"","filters":{},"directions":false,"notes":true,"page":2,"per_page":0,"order_by":[],"timezone":"America/New_York"}`)
	service, body, calls = routeSearchFixture(tablePath, query, 200, tableResponse)
	raw, err := service.GetFallbackDataTable(query)
	if err != nil || string(raw) != tableResponse || *calls != 1 || !body.closed {
		t.Fatalf("fallback route table: %s, %v", raw, err)
	}
}

func TestRouteSearchErrors(t *testing.T) {
	for _, path := range []string{filterPath, tablePath} {
		for _, tc := range []struct {
			input, response string
			status, calls   int
		}{
			{"", "", 200, 0}, {"[]", "", 200, 0}, {"null", "", 200, 0}, {"{", "", 200, 0},
			{"{}", "invalid", 200, 1}, {"{}", "{}", 307, 1}, {"{}", "{}", 503, 1},
		} {
			query := json.RawMessage(tc.input)
			service, body, calls := routeSearchFixture(path, query, tc.status, tc.response)
			var err error
			if path == filterPath {
				_, err = service.GetRoutesByFilter(query)
			} else {
				_, err = service.GetFallbackDataTable(query)
			}
			if err == nil || *calls != tc.calls || body.closed != (tc.calls == 1) || (tc.status != 200 && !errors.Is(err, route4me.InvalidStatusCode)) {
				t.Errorf("%s %q status %d: calls %d, closed %t, error %v", path, tc.input, tc.status, *calls, body.closed, err)
			}
		}
	}
	for _, response := range []string{"null", "[]", `{"data":false}`} {
		query := json.RawMessage("{}")
		service, _, _ := routeSearchFixture(filterPath, query, 200, response)
		if page, err := service.GetRoutesByFilter(query); page != nil || err == nil {
			t.Errorf("invalid page %q: %v, %v", response, page, err)
		}
	}
}

func ExampleV5Service_GetRoutesByFilter() {
	query := json.RawMessage(`{"filters":{"created_date":["2030-01-01","2030-01-31"]},"page":1,"per_page":20}`)
	service, _, _ := routeSearchFixture(filterPath, query, 200, `{"data":[{"route_name":"January route"}]}`)
	page, err := service.GetRoutesByFilter(query)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(string(page.Data[0]))
	// Output: {"route_name":"January route"}
}

func ExampleV5Service_GetRoutesByFilter_scheduledDate() {
	query := json.RawMessage(`{"filters":{"schedule_date":["2030-01-01","2030-01-02"]},"order_by":[["route_created_unix","desc"]],"timezone":"America/New_York","page":1,"per_page":30}`)
	service, _, _ := routeSearchFixture(filterPath, query, 200, `{"data":[],"meta":{"current_page":1}}`)
	page, err := service.GetRoutesByFilter(query)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(string(page.Meta))
	// Output: {"current_page":1}
}

func ExampleV5Service_GetFallbackDataTable() {
	query := json.RawMessage(`{"page":1,"per_page":10,"timezone":"UTC"}`)
	service, _, _ := routeSearchFixture(tablePath, query, 200, `{"data":[]}`)
	raw, err := service.GetFallbackDataTable(query)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(string(raw))
	// Output: {"data":[]}
}
