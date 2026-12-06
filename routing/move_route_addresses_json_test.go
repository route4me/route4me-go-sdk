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

func newMoveJSONFixture(id, payload, response string) (*routing.Service, *routeGeometryFixture) {
	service, fixture := newRouteGeometryFixture(http.MethodPut, payload, response)
	fixture.query = url.Values{"api_key": {"synthetic +&key"}, "route_id": {id}}
	return service, fixture
}

func TestMoveRouteAddressesJSONRequests(t *testing.T) {
	for _, base := range []string{"https://api.route4me.com", "https://move.invalid/prefix"} {
		for _, id := range []string{"", "route-a", "route +&/?雪"} {
			for _, payload := range []string{`{}`, " {\n\"addresses\": []\n} ", `{"addresses":[{"route_destination_id":9007199254740993,"sequence_no":0,"is_depot":false},{"route_destination_id":"9007199254740995","sequence_no":2,"is_depot":true}],"future":null,"same":1,"same":2}`} {
				service, fixture := newMoveJSONFixture(id, payload, `{}`)
				service.Client.BaseURL, fixture.base = base, base
				client := service.Client.Client
				redirects := 0
				client.CheckRedirect = func(*http.Request, []*http.Request) error { redirects++; return nil }
				policy := reflect.ValueOf(client.CheckRedirect).Pointer()
				body := json.RawMessage(payload)
				result, err := service.MoveAddressesToRouteJSON(id, body)
				if err != nil || result == nil || fixture.calls != 1 || !fixture.body.closed || string(body) != payload {
					t.Fatal("move JSON request changed", err)
				}
				result.Headers.Set("X-Synthetic", "changed")
				if fixture.headers.Get("X-Synthetic") != "original" || service.Client.Client != client || client.Transport != fixture || client.Timeout != 11*time.Second || reflect.ValueOf(client.CheckRedirect).Pointer() != policy || redirects != 0 {
					t.Fatal("move JSON changed shared client or header ownership")
				}
			}
		}
	}
}

type moveJSONOwnershipFixture struct {
	fixture *routeGeometryFixture
	caller  []byte
}

func (fixture moveJSONOwnershipFixture) RoundTrip(request *http.Request) (*http.Response, error) {
	fixture.caller[0] = 'x'
	return fixture.fixture.RoundTrip(request)
}

func TestMoveRouteAddressesJSONValidationAndOwnership(t *testing.T) {
	for _, body := range []string{"", `null`, `[]`, `"object"`, `true`, `{`, `{} {}`} {
		service, fixture := newMoveJSONFixture("r", "", "")
		result, err := service.MoveAddressesToRouteJSON("r", json.RawMessage(body))
		if err == nil || result != nil || fixture.calls != 0 {
			t.Fatal("non-object move body reached transport")
		}
	}
	body := json.RawMessage(`{"addresses":[]}`)
	service, fixture := newMoveJSONFixture("r", string(body), `{}`)
	service.Client.Client.Transport = moveJSONOwnershipFixture{fixture: fixture, caller: body}
	if _, err := service.MoveAddressesToRouteJSON("r", body); err != nil || fixture.calls != 1 || body[0] != 'x' {
		t.Fatal("move request retained caller byte ownership", err)
	}
}

func TestMoveRouteAddressesJSONResponses(t *testing.T) {
	for _, status := range []int{200, 201, 202, 204, 299} {
		for _, body := range []string{"", `null`, `[]`, `{"route_id":"synthetic","addresses":[{"route_destination_id":9007199254740993}],"future":184467440737095516160}`, `{"errors":["synthetic"]}`, "opaque\x00body"} {
			service, fixture := newMoveJSONFixture("r", `{}`, body)
			fixture.status = status
			result, err := service.MoveAddressesToRouteJSON("r", json.RawMessage(`{}`))
			if err != nil || result == nil || result.StatusCode != status || string(result.Body) != body || !fixture.body.closed {
				t.Fatal("raw move response changed", err)
			}
		}
	}
}

func TestMoveRouteAddressesJSONErrors(t *testing.T) {
	for _, status := range []int{301, 302, 303, 307, 308, 400, 404, 500} {
		service, fixture := newMoveJSONFixture("r", `{}`, "partial")
		fixture.status = status
		fixture.headers.Set("Location", "https://elsewhere.invalid/move")
		result, err := service.MoveAddressesToRouteJSON("r", json.RawMessage(`{}`))
		if !errors.Is(err, route4me.InvalidStatusCode) || result == nil || result.StatusCode != status || string(result.Body) != "partial" || fixture.calls != 1 || !fixture.body.closed {
			t.Fatal("move status or redirect handling changed")
		}
	}
	for _, status := range []int{200, 500} {
		service, fixture := newMoveJSONFixture("r", `{}`, "partial")
		fixture.status = status
		fixture.body.Reader = io.MultiReader(fixture.body.Reader, routeCustomDataReadFailure{})
		result, err := service.MoveAddressesToRouteJSON("r", json.RawMessage(`{}`))
		if !errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, route4me.InvalidStatusCode) || result == nil || string(result.Body) != "partial" || !fixture.body.closed {
			t.Fatal("move partial body or read error precedence changed")
		}
	}
	service, fixture := newMoveJSONFixture("r", `{}`, "")
	failure := errors.New("synthetic credential-bearing failure")
	fixture.err = failure
	result, err := service.MoveAddressesToRouteJSON("r", json.RawMessage(`{}`))
	if result != nil || !errors.Is(err, failure) || strings.Contains(err.Error(), "credential") || fixture.calls != 1 {
		t.Fatal("move transport error changed")
	}
	service.Client.BaseURL = "://invalid"
	fixture.calls = 0
	if result, err = service.MoveAddressesToRouteJSON("r", json.RawMessage(`{}`)); result != nil || err == nil || fixture.calls != 0 {
		t.Fatal("invalid move URL reached transport")
	}
}

func ExampleService_MoveAddressesToRouteJSON() {
	body := json.RawMessage(`{"addresses":[{"route_destination_id":123,"sequence_no":0,"is_depot":true}]}`)
	service, _ := newMoveJSONFixture("route-a", string(body), `{"route_id":"route-a"}`)
	response, err := service.MoveAddressesToRouteJSON("route-a", body)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(response.StatusCode, string(response.Body))
	// Output: 200 {"route_id":"route-a"}
}
