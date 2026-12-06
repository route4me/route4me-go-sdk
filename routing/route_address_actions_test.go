package routing_test

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/routing"
)

const exampleDestinationID = 9007199254740993

func routeAddressFixture(method, payload string, status int, response io.Reader) (*routing.Service, *int) {
	client := route4me.NewClientWithOptions("sample +&", time.Second, "https://example.invalid/prefix")
	calls := 0
	client.Client.Transport = destinationDeleteTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		if calls != 1 || req.Method != method || req.URL.Host != "example.invalid" || req.URL.Path != "/prefix/api.v4/address.php" ||
			req.URL.RawQuery != "api_key=sample+%2B%26&route_destination_id=9007199254740993&route_id=route+%2Fone" || req.Header.Get("Accept") != "application/json" {
			return nil, errors.New("unexpected route address request")
		}
		if payload == "" {
			if req.Body != nil || req.Header.Get("Content-Type") != "" {
				return nil, errors.New("unexpected DELETE body")
			}
		} else {
			if req.Body == nil || req.GetBody != nil || req.Header.Get("Content-Type") != "application/json" {
				return nil, errors.New("unexpected detection headers")
			}
			defer req.Body.Close()
			data, err := io.ReadAll(req.Body)
			if err != nil || string(data) != payload {
				return nil, errors.New("unexpected detection payload")
			}
		}
		return &http.Response{StatusCode: status, Header: http.Header{"Location": {"https://elsewhere.invalid/"}}, Body: io.NopCloser(response)}, nil
	})
	return &routing.Service{Client: client}, &calls
}

func TestRouteAddressActions(t *testing.T) {
	type update func(*routing.Service, string, int64, bool) (*routing.Address, error)
	for _, tc := range []struct {
		field string
		call  update
	}{
		{"is_visited", (*routing.Service).SetDestinationDetectedVisited},
		{"is_departed", (*routing.Service).SetDestinationDetectedDeparted},
	} {
		for _, value := range []bool{true, false} {
			payload := fmt.Sprintf(`{"%s":%t}`, tc.field, value)
			s, calls := routeAddressFixture(http.MethodPut, payload, 200, strings.NewReader(`{"route_destination_id":9007199254740993,"alias":"changed"}`))
			out, err := tc.call(s, "route /one", exampleDestinationID, value)
			if err != nil || out == nil || out.RouteDestinationID.String() != "9007199254740993" || out.Alias != "changed" || *calls != 1 {
				t.Fatalf("detection = (%v, %v)", out, err)
			}
		}
	}
	for _, value := range []bool{false, true} {
		s, calls := routeAddressFixture(http.MethodDelete, "", 200, strings.NewReader(fmt.Sprintf(`{"deleted":%t}`, value)))
		if got, err := s.DeleteDestinationByRouteID("route /one", exampleDestinationID); err != nil || got != value || *calls != 1 {
			t.Fatalf("deletion = (%t, %v)", got, err)
		}
	}
}

func TestRouteAddressActionErrors(t *testing.T) {
	for _, body := range []string{"null", "[]", `{} {}`} {
		s, calls := routeAddressFixture(http.MethodPut, `{"is_visited":false}`, 200, strings.NewReader(body))
		if out, err := s.SetDestinationDetectedVisited("route /one", exampleDestinationID, false); out != nil || err == nil || *calls != 1 {
			t.Fatal("invalid destination accepted")
		}
	}
	for _, body := range []string{"null", "{}", `{"deleted":null}`, `{"deleted":"yes"}`} {
		s, calls := routeAddressFixture(http.MethodDelete, "", 200, strings.NewReader(body))
		if ok, err := s.DeleteDestinationByRouteID("route /one", exampleDestinationID); ok || err == nil || *calls != 1 {
			t.Fatal("invalid deletion accepted")
		}
	}
	s, calls := routeAddressFixture(http.MethodPut, `{"is_departed":true}`, 307, strings.NewReader("redirect body"))
	out, err := s.SetDestinationDetectedDeparted("route /one", exampleDestinationID, true)
	var failure *routing.RouteStatusHTTPError
	if out != nil || !errors.As(err, &failure) || failure.StatusCode != 307 || string(failure.Body) != "redirect body" || *calls != 1 || s.Client.Client.CheckRedirect != nil {
		t.Fatal("redirect handling changed")
	}
	s, _ = routeAddressFixture(http.MethodDelete, "", 200, io.MultiReader(strings.NewReader("partial"), dataTableReadError{}))
	if _, err := s.DeleteDestinationByRouteID("route /one", exampleDestinationID); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal("partial read failure lost")
	}
	s, calls = routeAddressFixture("", "", 200, strings.NewReader(""))
	if _, err := s.SetDestinationDetectedVisited("", 1, true); err == nil {
		t.Fatal("missing route ID accepted")
	}
	if _, err := s.DeleteDestinationByRouteID("", 1); err == nil || *calls != 0 {
		t.Fatal("invalid request reached the transport")
	}
}

func ExampleService_SetDestinationDetectedVisited() {
	s, _ := routeAddressFixture(http.MethodPut, `{"is_visited":false}`, 200, strings.NewReader(`{"is_visited":false}`))
	address, err := s.SetDestinationDetectedVisited("route /one", exampleDestinationID, false)
	if err != nil {
		panic(err)
	}
	fmt.Println(address.IsVisited)
	// Output: false
}

func ExampleService_SetDestinationDetectedDeparted() {
	s, _ := routeAddressFixture(http.MethodPut, `{"is_departed":true}`, 200, strings.NewReader(`{"is_departed":true}`))
	address, err := s.SetDestinationDetectedDeparted("route /one", exampleDestinationID, true)
	if err != nil {
		panic(err)
	}
	fmt.Println(address.IsDeparted)
	// Output: true
}

func ExampleService_DeleteDestinationByRouteID() {
	s, _ := routeAddressFixture(http.MethodDelete, "", 200, strings.NewReader(`{"deleted":true}`))
	deleted, err := s.DeleteDestinationByRouteID("route /one", exampleDestinationID)
	if err != nil {
		panic(err)
	}
	fmt.Println(deleted)
	// Output: true
}

func ExampleService_UpdateAddress() {
	const response = `{"route_destination_id":101,"alias":"Receiving"}`
	s, _ := newOptimizationFixture(http.MethodPut, "/api.v4/address.php", url.Values{"route_id": {"route-one"}, "route_destination_id": {"101"}},
		`{"route_id":"route-one","route_destination_id":101,"alias":"Receiving"}`, response)
	address, err := s.UpdateAddress(&routing.Address{RouteID: "route-one", RouteDestinationID: "101", Alias: "Receiving"})
	if err != nil {
		panic(err)
	}
	fmt.Println(address.RouteDestinationID, address.Alias)
	// Output: 101 Receiving
}
