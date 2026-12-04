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
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/routing"
)

type addOrdersFixture struct {
	query        url.Values
	payload      string
	status       int
	headers      http.Header
	body         *noteFileReader
	transportErr error
	calls        int
}

func (fixture *addOrdersFixture) RoundTrip(request *http.Request) (*http.Response, error) {
	fixture.calls++
	if fixture.calls != 1 || request.Method != http.MethodPut || request.URL.Scheme != "https" || request.URL.Host != "example.invalid" ||
		request.URL.Path != "/prefix/api.v4/route.php" || !reflect.DeepEqual(request.URL.Query(), fixture.query) ||
		request.Header.Get("Content-Type") != "application/json" || request.Body == nil {
		return nil, errors.New("unexpected add-orders request")
	}
	defer request.Body.Close()
	body, err := io.ReadAll(request.Body)
	if err != nil || request.ContentLength != int64(len(body)) {
		return nil, errors.New("unexpected add-orders body length")
	}
	decode := func(data string) (interface{}, error) {
		decoder := json.NewDecoder(strings.NewReader(data))
		decoder.UseNumber()
		var value interface{}
		if err := decoder.Decode(&value); err != nil {
			return nil, err
		}
		if err := decoder.Decode(new(interface{})); err != io.EOF {
			return nil, errors.New("extra add-orders JSON data")
		}
		return value, nil
	}
	got, err := decode(string(body))
	if err != nil {
		return nil, err
	}
	want, err := decode(fixture.payload)
	if err != nil || !reflect.DeepEqual(got, want) {
		return nil, errors.New("unexpected add-orders fields or JSON types")
	}
	if fixture.transportErr != nil {
		return nil, fixture.transportErr
	}
	return &http.Response{StatusCode: fixture.status, Header: fixture.headers, Body: fixture.body, Request: request}, nil
}

func newAddOrdersFixture(payload, response string) (*routing.Service, *addOrdersFixture) {
	fixture := &addOrdersFixture{
		query:   url.Values{"route_id": {"synthetic +/?=route"}, "api_key": {"synthetic +&key"}, "format": {"json"}},
		payload: payload, status: http.StatusOK, headers: http.Header{"Content-Type": {"application/json"}},
		body: &noteFileReader{Reader: strings.NewReader(response)},
	}
	client := route4me.NewClientWithOptions("synthetic +&key", 9*time.Second, "https://example.invalid/prefix")
	client.Client.Transport = fixture
	return &routing.Service{Client: client}, fixture
}

func TestAddOrdersToRouteRequest(t *testing.T) {
	addresses := []json.RawMessage{
		json.RawMessage(`{"address":"Synthetic depot","is_depot":true,"lat":0,"lng":0}`),
		json.RawMessage(`{"order_id":701,"address":"Synthetic destination","lat":12.25,"lng":0,"alias":"Drop +&\"雪","time":120,"custom_fields":{"reference":"synthetic\nmetadata"}}`),
		json.RawMessage(`{"order_id":702}`),
	}
	const addressJSON = `[{"address":"Synthetic depot","is_depot":true,"lat":0,"lng":0},{"order_id":701,"address":"Synthetic destination","lat":12.25,"lng":0,"alias":"Drop +&\"雪","time":120,"custom_fields":{"reference":"synthetic\nmetadata"}},{"order_id":702}]`
	for _, redirect := range []*int{nil, new(int), func() *int { value := 1; return &value }()} {
		for _, parameters := range []json.RawMessage{nil, json.RawMessage(`{}`), json.RawMessage(`{"disable_optimization":false,"route_time":0,"route_name":"","rt":false,"route_date":9007199254740993}`)} {
			payload := `{"addresses":` + addressJSON
			if parameters != nil {
				payload += `,"parameters":` + string(parameters)
			}
			payload += `}`
			service, fixture := newAddOrdersFixture(payload,
				`{"route_id":"updated-route","optimization_problem_id":"synthetic-optimization","member_id":9007199254740993,"parameters":{"route_name":"Updated","route_time":0,"disable_optimization":false},"addresses":[{"is_depot":true,"lat":0,"lng":0},{"order_id":701,"route_destination_id":"9007199254740995","lat":12.25,"lng":0,"custom_fields":{"reference":"retained"}},{"order_id":702}]}`)
			query := &routing.AddOrdersToRouteQuery{RouteID: "synthetic +/?=route", Redirect: redirect}
			if redirect != nil {
				fixture.query.Set("redirect", fmt.Sprint(*redirect))
			}
			before, err := json.Marshal(addresses)
			if err != nil {
				t.Fatal(err)
			}
			queryBefore, paramsBefore := *query, string(parameters)
			client, httpClient := service.Client, service.Client.Client
			route, err := service.AddOrdersToRoute(query, addresses, parameters)
			after, marshalErr := json.Marshal(addresses)
			if err != nil || route == nil || route.ID != "updated-route" || route.ProblemID != "synthetic-optimization" || route.MemberID != 9007199254740993 || route.Parameters.Name != "Updated" || len(route.Addresses) != 3 || route.Addresses[1].OrderID != 701 || route.Addresses[2].OrderID != 702 || route.Addresses[1].RouteDestinationID.String() != "9007199254740995" || route.Addresses[1].CustomFields["reference"] != "retained" {
				t.Fatal("updated route response was not preserved")
			}
			if marshalErr != nil || string(before) != string(after) || !reflect.DeepEqual(*query, queryBefore) || string(parameters) != paramsBefore || fixture.calls != 1 || !fixture.body.closed {
				t.Fatal("add-orders input ownership or response closure changed")
			}
			if service.Client != client || client.Client != httpClient || httpClient.Transport != fixture || httpClient.Timeout != 9*time.Second || client.BaseURL != "https://example.invalid/prefix" || client.APIKey != "synthetic +&key" {
				t.Fatal("configured route client changed")
			}
		}
	}
}

func TestAddOrdersToRouteInvalidInput(t *testing.T) {
	service, fixture := newAddOrdersFixture("", "")
	address := []json.RawMessage{json.RawMessage(`{"order_id":701}`)}
	for _, query := range []*routing.AddOrdersToRouteQuery{nil, {}} {
		if route, err := service.AddOrdersToRoute(query, address, nil); route != nil || err == nil {
			t.Fatal("missing route ID accepted")
		}
	}
	query := &routing.AddOrdersToRouteQuery{RouteID: "route"}
	for _, addresses := range [][]json.RawMessage{nil, {}, {nil}, {json.RawMessage(`null`)}, {json.RawMessage(`[]`)}, {json.RawMessage(`false`)}, {json.RawMessage(`1`)}, {json.RawMessage(`{`)}, {json.RawMessage(" \n\t")}, {json.RawMessage(`{} {}`)}} {
		if route, err := service.AddOrdersToRoute(query, addresses, nil); route != nil || err == nil {
			t.Fatal("missing or invalid addresses accepted")
		}
	}
	for _, parameters := range []string{"", "{", "null", "[]", "false", "1", `"text"`, "{} trailing"} {
		if route, err := service.AddOrdersToRoute(query, address, json.RawMessage(parameters)); route != nil || err == nil {
			t.Fatal("non-object parameters accepted")
		}
	}
	if fixture.calls != 0 {
		t.Fatal("invalid request reached transport")
	}
}

func TestAddOrdersToRouteErrorsAndRedirects(t *testing.T) {
	cause := errors.New("synthetic transport detail")
	for _, failure := range []string{"transport", "read", "http-read", "json", "null", "http", "201", "302", "307"} {
		t.Run(failure, func(t *testing.T) {
			service, fixture := newAddOrdersFixture(`{"addresses":[{"order_id":701}]}`, `{`)
			switch failure {
			case "transport":
				fixture.transportErr = cause
			case "http", "http-read":
				fixture.status = http.StatusBadRequest
			case "201":
				fixture.status = http.StatusCreated
			case "302":
				fixture.status = http.StatusFound
			case "307":
				fixture.status = http.StatusTemporaryRedirect
			case "null":
				fixture.body.Reader = strings.NewReader("null")
			}
			if failure == "read" || failure == "http-read" {
				fixture.body.Reader = io.MultiReader(strings.NewReader("partial"), noteReadFailure{})
			}
			fixture.headers.Set("Location", "https://elsewhere.invalid/route")
			redirects, redirect := 0, 1
			fixture.query.Set("redirect", "1")
			policy := errors.New("original redirect policy")
			service.Client.Client.CheckRedirect = func(*http.Request, []*http.Request) error { redirects++; return policy }
			route, err := service.AddOrdersToRoute(&routing.AddOrdersToRouteQuery{RouteID: "synthetic +/?=route", Redirect: &redirect}, []json.RawMessage{json.RawMessage(`{"order_id":701}`)}, nil)
			if route != nil || err == nil || fixture.calls != 1 || redirects != 0 || (failure != "transport" && !fixture.body.closed) || service.Client.Client.CheckRedirect(nil, nil) != policy || redirects != 1 {
				t.Fatal("route update replayed or changed error/closure/policy behavior")
			}
			switch failure {
			case "transport":
				var urlErr *url.Error
				if !errors.Is(err, cause) || !errors.As(err, &urlErr) || strings.Contains(err.Error(), "api_key") || strings.Contains(err.Error(), "synthetic") {
					t.Fatal("transport cause was lost or request details exposed")
				}
			case "read", "http-read":
				if !errors.Is(err, io.ErrUnexpectedEOF) {
					t.Fatal("read error was lost")
				}
			case "json":
				var syntaxErr *json.SyntaxError
				if !errors.As(err, &syntaxErr) {
					t.Fatal("JSON error was lost")
				}
			case "null":
			default:
				var httpErr *routing.AddOrdersToRouteHTTPError
				if !errors.Is(err, route4me.InvalidStatusCode) || !errors.As(err, &httpErr) || httpErr.StatusCode != fixture.status || string(httpErr.Body) != "{" || httpErr.Header.Get("Location") != "https://elsewhere.invalid/route" {
					t.Fatal("HTTP response status, headers or body were lost")
				}
				httpErr.Header.Set("Location", "changed")
				if fixture.headers.Get("Location") != "https://elsewhere.invalid/route" {
					t.Fatal("error headers alias the transport")
				}
			}
		})
	}
}

func ExampleService_AddOrdersToRoute() {
	// The in-memory transport validates a synthetic route update without a provider.
	service, _ := newAddOrdersFixture(`{"addresses":[{"address":"Synthetic depot","is_depot":true,"lat":0,"lng":0},{"order_id":701,"address":"Synthetic destination","lat":12.25,"lng":-45.5,"custom_fields":{"reference":"example"}},{"order_id":702}],"parameters":{"disable_optimization":false,"route_time":0}}`,
		`{"route_id":"synthetic-route","addresses":[{"is_depot":true,"lat":0,"lng":0},{"order_id":701,"lat":12.25,"lng":-45.5},{"order_id":702}]}`)
	typedAddress, err := json.Marshal(routing.Address{OrderID: 701, AddressString: "Synthetic destination", Latitude: 12.25, Longitude: -45.5, CustomFields: map[string]string{"reference": "example"}})
	if err != nil {
		fmt.Println("Encode address failed:", err)
		return
	}
	addresses := []json.RawMessage{
		json.RawMessage(`{"address":"Synthetic depot","is_depot":true,"lat":0,"lng":0}`),
		typedAddress,
		json.RawMessage(`{"order_id":702}`),
	}
	route, err := service.AddOrdersToRoute(&routing.AddOrdersToRouteQuery{RouteID: "synthetic +/?=route"}, addresses,
		json.RawMessage(`{"disable_optimization":false,"route_time":0}`))
	if err != nil {
		fmt.Println("Add orders failed:", err)
		return
	}
	fmt.Printf("%s has %d destinations; orders %d, %d\n", route.ID, len(route.Addresses), route.Addresses[1].OrderID, route.Addresses[2].OrderID)
	// Output: synthetic-route has 3 destinations; orders 701, 702
}
