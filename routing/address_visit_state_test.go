package routing_test

import (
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
	"github.com/route4me/route4me-go-sdk/routing"
)

type visitStateFixture struct {
	base, path, payload string
	query               url.Values
	status, calls       int
	body                *noteFileReader
	err                 error
}

func (f *visitStateFixture) RoundTrip(req *http.Request) (*http.Response, error) {
	f.calls++
	if f.calls != 1 || req.Method != http.MethodPut || req.URL.Scheme+"://"+req.URL.Host+req.URL.EscapedPath() != f.base+f.path || req.URL.RawQuery != f.query.Encode() || req.URL.Fragment != "" || req.Header.Get("Authorization") != "" || req.GetBody != nil {
		return nil, errors.New("unexpected synthetic visit-state request")
	}
	if f.payload == "" {
		if req.Body != nil || req.ContentLength != 0 || req.Header.Get("Content-Type") != "" || req.Header.Get("Accept") != "" {
			return nil, errors.New("unexpected API visit body or headers")
		}
	} else {
		if req.Body == nil || req.Header.Get("Content-Type") != "application/json" || req.Header.Get("Accept") != "application/json" {
			return nil, errors.New("missing combined flag body or headers")
		}
		defer req.Body.Close()
		payload, err := io.ReadAll(req.Body)
		if err != nil || string(payload) != f.payload || req.ContentLength != int64(len(payload)) {
			return nil, errors.New("combined flag body changed")
		}
	}
	if f.err != nil {
		return nil, f.err
	}
	return &http.Response{StatusCode: f.status, Body: f.body, Header: http.Header{"Location": {"https://elsewhere.invalid/never-follow"}}, Request: req}, nil
}

func newVisitStateFixture(base string, combined bool, visited, departed bool, memberID int64, response string) (*routing.Service, *visitStateFixture) {
	client := route4me.NewClientWithOptions("synthetic +&?", 11*time.Second, base)
	f := &visitStateFixture{base: base, status: 200, body: &noteFileReader{Reader: strings.NewReader(response)}, query: url.Values{"api_key": {"synthetic +&?"}, "route_id": {"route /?&"}}}
	if combined {
		f.path = "/api.v4/address.php"
		f.query.Set("route_destination_id", "9007199254740993")
		f.payload = fmt.Sprintf(`{"is_visited":%t,"is_departed":%t}`, visited, departed)
	} else {
		f.path = "/api/address/update_address_visited.php"
		f.query.Set("address_id", "9007199254740993 /?&")
		f.query.Set("member_id", strconv.FormatInt(memberID, 10))
		value := "0"
		if visited {
			value = "1"
		}
		f.query.Set("is_visited", value)
	}
	client.Client.Transport = f
	return &routing.Service{Client: client}, f
}

func callVisitState(s *routing.Service, combined bool) (bool, error) {
	if combined {
		r, err := s.SetDestinationDetectedFlags("route /?&", exampleDestinationID, false, false)
		return r != nil, err
	}
	r, err := s.SetAddressVisitedForMember("route /?&", "9007199254740993 /?&", 0, false)
	return r != nil, err
}

func TestAddressVisitStateRequests(t *testing.T) {
	for _, base := range []string{"https://api.route4me.com", "https://example.invalid/prefix"} {
		for _, visited := range []bool{false, true} {
			for _, departed := range []bool{false, true} {
				body := fmt.Sprintf(`{"route_destination_id":9007199254740993,"is_visited":%t,"is_departed":%t}`, visited, departed)
				s, f := newVisitStateFixture(base, true, visited, departed, 0, body)
				r, err := s.SetDestinationDetectedFlags("route /?&", exampleDestinationID, visited, departed)
				if err != nil || r.RouteDestinationID.String() != "9007199254740993" || r.IsVisited != visited || r.IsDeparted != departed || f.calls != 1 || !f.body.closed {
					t.Fatalf("combined flags changed: %v", err)
				}
			}
			for _, memberID := range []int64{0, 9223372036854775807} {
				s, f := newVisitStateFixture(base, false, visited, false, memberID, "opaque synthetic response\n")
				client := s.Client.Client
				client.CheckRedirect = func(*http.Request, []*http.Request) error { return nil }
				policy := reflect.ValueOf(client.CheckRedirect).Pointer()
				raw, err := s.SetAddressVisitedForMember("route /?&", "9007199254740993 /?&", memberID, visited)
				if err != nil || string(raw) != "opaque synthetic response\n" || f.calls != 1 || !f.body.closed || s.Client.Client != client || client.Transport != f || client.Timeout != 11*time.Second || reflect.ValueOf(client.CheckRedirect).Pointer() != policy {
					t.Fatalf("API visit request or ownership changed: %v", err)
				}
			}
		}
	}
}

func TestAddressVisitStateResponses(t *testing.T) {
	for _, body := range []string{"", "1", `{"status":false,"unknown":9007199254740993}`, "not a JSON response\n"} {
		s, f := newVisitStateFixture("https://example.invalid", false, false, false, 0, body)
		raw, err := s.SetAddressVisitedForMember("route /?&", "9007199254740993 /?&", 0, false)
		if err != nil || string(raw) != body || f.calls != 1 || !f.body.closed {
			t.Fatalf("opaque API response was interpreted: %v", err)
		}
	}
	for _, body := range []string{"", "null", "[]", `{`, `{} {}`, `{"is_visited":"private-invalid"}`} {
		s, f := newVisitStateFixture("https://example.invalid", true, false, false, 0, body)
		result, err := s.SetDestinationDetectedFlags("route /?&", exampleDestinationID, false, false)
		if result != nil || err == nil || strings.Contains(err.Error(), "private-invalid") || f.calls != 1 || !f.body.closed {
			t.Fatal("malformed combined response accepted or echoed")
		}
	}
}

func TestAddressVisitStateErrors(t *testing.T) {
	for _, combined := range []bool{false, true} {
		for _, status := range []int{201, 302, 307, 308, 400, 503} {
			s, f := newVisitStateFixture("https://example.invalid", combined, false, false, 0, "synthetic private body")
			f.status = status
			hasResult, err := callVisitState(s, combined)
			var failure *routing.RouteStatusHTTPError
			if hasResult || !errors.As(err, &failure) || failure.StatusCode != status || string(failure.Body) != "synthetic private body" || strings.Contains(err.Error(), "private") || f.calls != 1 || !f.body.closed {
				t.Fatal("HTTP error lost, echoed or followed")
			}
		}
		for _, status := range []int{200, 503} {
			s, f := newVisitStateFixture("https://example.invalid", combined, false, false, 0, "")
			f.status = status
			f.body.Reader = io.MultiReader(strings.NewReader("partial"), dataTableReadError{})
			hasResult, err := callVisitState(s, combined)
			var failure *routing.RouteStatusHTTPError
			if hasResult || !errors.Is(err, io.ErrUnexpectedEOF) || errors.As(err, &failure) || f.calls != 1 || !f.body.closed {
				t.Fatal("read error precedence changed")
			}
		}
		s, f := newVisitStateFixture("https://example.invalid", combined, false, false, 0, "")
		cause := errors.New("synthetic private transport cause")
		f.err = cause
		hasResult, err := callVisitState(s, combined)
		if hasResult || !errors.Is(err, cause) || strings.Contains(err.Error(), "private") || strings.Contains(err.Error(), "api_key") || f.calls != 1 {
			t.Fatal("transport cause lost or echoed")
		}
	}
}

func TestAddressVisitStateValidation(t *testing.T) {
	s, f := newVisitStateFixture("https://example.invalid", true, false, false, 0, "")
	if r, err := s.SetDestinationDetectedFlags("", 1, true, true); r != nil || err == nil || f.calls != 0 {
		t.Fatal("missing route reached combined transport")
	}
	for _, ids := range [][2]string{{"", "address"}, {"route", ""}} {
		if raw, err := s.SetAddressVisitedForMember(ids[0], ids[1], 0, false); raw != nil || err == nil || f.calls != 0 {
			t.Fatal("missing route/address reached API transport")
		}
	}
}

func ExampleService_SetDestinationDetectedFlags() {
	// The fixture selects the published API host with NewClientWithOptions and
	// installs an in-memory transport; no route or destination is changed remotely.
	s, _ := newVisitStateFixture("https://api.route4me.com", true, true, true, 0, `{"is_visited":true,"is_departed":true}`)
	address, err := s.SetDestinationDetectedFlags("route /?&", exampleDestinationID, true, true)
	if err != nil {
		fmt.Println("flag update failed")
		return
	}
	fmt.Println(address.IsVisited, address.IsDeparted)
	// Output: true true
}

func ExampleService_SetAddressVisitedForMember() {
	// This demonstrates the exact /api/address/ PUT, using a synthetic opaque
	// response rather than assuming a provider acknowledgment schema.
	s, _ := newVisitStateFixture("https://api.route4me.com", false, false, false, 7, "synthetic acknowledgment")
	body, err := s.SetAddressVisitedForMember("route /?&", "9007199254740993 /?&", 7, false)
	if err != nil {
		fmt.Println("visit update failed")
		return
	}
	fmt.Println(string(body))
	// Output: synthetic acknowledgment
}
