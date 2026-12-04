package routing_test

import (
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

func newMarkerFixture(method, path string, query url.Values, code int, reply string) (*routing.Service, *int) {
	client := route4me.NewClientWithOptions("synthetic +&", route4me.DefaultTimeout, "https://example.invalid/prefix")
	query.Set("api_key", client.APIKey)
	calls := 0
	client.Client.Transport = calendarTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		if calls != 1 || req.Method != method || req.URL.Scheme != "https" || req.URL.Host != "example.invalid" ||
			req.URL.Path != "/prefix"+path || !reflect.DeepEqual(req.URL.Query(), query) || req.Body != nil {
			return nil, errors.New("unexpected destination marker request")
		}
		head := http.Header{}
		if code == http.StatusTemporaryRedirect {
			head.Set("Location", "/unexpected")
		}
		return &http.Response{StatusCode: code, Header: head, Body: io.NopCloser(strings.NewReader(reply)), Request: req}, nil
	})
	return &routing.Service{Client: client}, &calls
}

func TestRouteDestinationMarkers(t *testing.T) {
	marker := routing.DestinationMarker{RouteID: "route/?+", AddressID: "9007199254740993"}
	for _, tc := range []struct {
		enabled bool
		value   string
	}{
		{true, "1"}, {false, "0"},
	} {
		query := func(field string) url.Values {
			return url.Values{"route_id": {marker.RouteID}, "address_id": {marker.AddressID}, field: {tc.value}}
		}
		service, calls := newMarkerFixture(http.MethodGet, "/actions/address/update_address_visited.php", query("is_visited"), http.StatusOK, `"9007199254740993"`)
		count, err := service.SetAddressVisitedLegacy(marker, tc.enabled)
		if err != nil || count != 9007199254740993 || *calls != 1 {
			t.Fatalf("visit count = %d, %v", count, err)
		}
		member := int64(0)
		withMember := marker
		withMember.MemberID = &member
		expected := query("is_visited")
		expected.Set("member_id", "0")
		service, calls = newMarkerFixture(http.MethodPut, "/actions/address/update_address_visited.php", expected, http.StatusOK, `{"status":false}`)
		ok, err := service.SetAddressVisited(withMember, tc.enabled)
		if err != nil || ok || *calls != 1 {
			t.Fatalf("visit status = %t, %v", ok, err)
		}
		service, calls = newMarkerFixture(http.MethodGet, "/api/route/mark_address_departed.php", query("is_departed"), http.StatusOK, `{"status":true}`)
		ok, err = service.SetAddressDepartedLegacy(marker, tc.enabled)
		if err != nil || !ok || *calls != 1 {
			t.Fatalf("departure status = %t, %v", ok, err)
		}
	}
}

func TestRouteDestinationMarkerErrors(t *testing.T) {
	marker := routing.DestinationMarker{RouteID: "r", AddressID: "a"}
	q := url.Values{"route_id": {"r"}, "address_id": {"a"}, "is_visited": {"0"}}
	for _, tc := range []struct {
		code  int
		reply string
	}{
		{http.StatusNotFound, "missing"}, {http.StatusTemporaryRedirect, "redirect"}, {http.StatusOK, "null"}, {http.StatusOK, "1.2"}, {http.StatusOK, "0 trailing"},
	} {
		service, calls := newMarkerFixture(http.MethodGet, "/actions/address/update_address_visited.php", q, tc.code, tc.reply)
		count, err := service.SetAddressVisitedLegacy(marker, false)
		if err == nil || count != 0 || *calls != 1 {
			t.Fatalf("unexpected count or error: %d, %v", count, err)
		}
		if tc.code != http.StatusOK {
			var e *routing.RouteStatusHTTPError
			if !errors.As(err, &e) || e.StatusCode != tc.code || string(e.Body) != tc.reply {
				t.Fatalf("HTTP error = %v", err)
			}
		}
	}
	service, calls := newMarkerFixture(http.MethodPut, "/actions/address/update_address_visited.php", q, http.StatusOK, "{}")
	if _, err := service.SetAddressVisited(routing.DestinationMarker{RouteID: "r"}, false); err == nil || *calls != 0 {
		t.Fatal("missing address ID sent a request")
	}
	if _, err := service.SetAddressDepartedLegacy(routing.DestinationMarker{AddressID: "a"}, true); err == nil || *calls != 0 {
		t.Fatal("missing route ID sent a request")
	}
	if _, err := service.SetAddressVisited(marker, false); err == nil || *calls != 1 {
		t.Fatal("missing status flag accepted")
	}
}

func ExampleService_SetAddressVisitedLegacy() {
	service, _ := newMarkerFixture(http.MethodGet, "/actions/address/update_address_visited.php",
		url.Values{"route_id": {"r"}, "address_id": {"42"}, "is_visited": {"0"}}, http.StatusOK, "1")
	count, err := service.SetAddressVisitedLegacy(routing.DestinationMarker{RouteID: "r", AddressID: "42"}, false)
	fmt.Println(count, err)
	// Output: 1 <nil>
}

func ExampleService_SetAddressDepartedLegacy() {
	service, _ := newMarkerFixture(http.MethodGet, "/api/route/mark_address_departed.php",
		url.Values{"route_id": {"r"}, "address_id": {"42"}, "is_departed": {"1"}}, http.StatusOK, `{"status":true}`)
	ok, err := service.SetAddressDepartedLegacy(routing.DestinationMarker{RouteID: "r", AddressID: "42"}, true)
	fmt.Println(ok, err)
	// Output: true <nil>
}

func ExampleService_SetAddressVisited() {
	service, _ := newMarkerFixture(http.MethodPut, "/actions/address/update_address_visited.php",
		url.Values{"route_id": {"r"}, "address_id": {"42"}, "is_visited": {"1"}}, http.StatusOK, `{"status":true}`)
	ok, err := service.SetAddressVisited(routing.DestinationMarker{RouteID: "r", AddressID: "42"}, true)
	fmt.Println(ok, err)
	// Output: true <nil>
}
