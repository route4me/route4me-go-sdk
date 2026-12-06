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

func v5RouteDeleteFixture(key, ids string, status int, response io.Reader) (*routing.V5Service, *routeStatusBody, *int) {
	s := routing.NewV5Service(key)
	body := &routeStatusBody{Reader: response}
	calls := 0
	s.Client.Client.Transport = calendarTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		want := url.Values{"api_key": {key}, "route_id": {ids}}
		if calls != 1 || req.Method != http.MethodDelete || req.URL.Scheme != "https" || req.URL.Host != "wh.route4me.com" ||
			req.URL.Path != "/modules/api/v5.0/routes/delete" || req.URL.RawQuery != want.Encode() || req.Body != nil ||
			req.Header.Get("Accept") != "application/json" || req.Header.Get("Content-Type") != "" {
			return nil, errors.New("unexpected v5 route deletion request")
		}
		return &http.Response{StatusCode: status, Body: body, Header: http.Header{"Location": {"https://example.invalid/job"}}}, nil
	})
	return s, body, &calls
}

func TestV5RouteDeletion(t *testing.T) {
	ids := []string{"route/車", "01 +&", "route/車"}
	before := append([]string(nil), ids...)
	const ack = `{"deleted":false,"async":true,"route_id":"route/車","route_ids":["route/車","01 +&","route/車"]}`
	s, body, calls := v5RouteDeleteFixture("key +&", strings.Join(ids, ","), 202, strings.NewReader(ack))
	result, err := s.DeleteRoutes(ids...)
	if err != nil || result == nil || result.Deleted || result.Async == nil || !*result.Async || result.RouteID != ids[0] ||
		!reflect.DeepEqual(result.RouteIDs, before) || !reflect.DeepEqual(ids, before) || !body.closed || *calls != 1 {
		t.Fatalf("queued response = (%v, %v)", result, err)
	}
	for _, tc := range []struct {
		reply    string
		hasAsync bool
	}{
		{`{"deleted":true}`, false}, {`{"deleted":true,"async":false}`, true},
	} {
		s, body, _ = v5RouteDeleteFixture("key", "one", 200, strings.NewReader(tc.reply))
		result, err = s.DeleteRoutes("one")
		if err != nil || result == nil || !result.Deleted || (result.Async != nil) != tc.hasAsync ||
			(result.Async != nil && *result.Async) || !body.closed {
			t.Fatalf("immediate response = (%v, %v)", result, err)
		}
	}
}

func TestV5RouteDeletionErrors(t *testing.T) {
	s, _, calls := v5RouteDeleteFixture("key", "", 200, strings.NewReader("{}"))
	for _, ids := range [][]string{nil, {}, {""}, {"a", ""}, {"a,b"}} {
		if got, err := s.DeleteRoutes(ids...); got != nil || err == nil || *calls != 0 {
			t.Fatal("ambiguous or empty selection reached transport")
		}
	}
	for _, reply := range []string{"null", "{}{}", "[]", `{"async":"yes"}`} {
		s, body, calls := v5RouteDeleteFixture("key", "one", 200, strings.NewReader(reply))
		if got, err := s.DeleteRoutes("one"); got != nil || err == nil || !body.closed || *calls != 1 {
			t.Fatal("invalid route deletion response accepted")
		}
	}
	for _, status := range []int{307, 400, 503} {
		s, body, calls := v5RouteDeleteFixture("key", "one", status, strings.NewReader("problem"))
		if got, err := s.DeleteRoutes("one"); got != nil || !errors.Is(err, route4me.InvalidStatusCode) || !body.closed || *calls != 1 {
			t.Fatal("unexpected HTTP error handling")
		}
	}
	s, body, _ := v5RouteDeleteFixture("key", "one", 200, io.MultiReader(strings.NewReader("partial"), dataTableReadError{}))
	if got, err := s.DeleteRoutes("one"); got != nil || !errors.Is(err, io.ErrUnexpectedEOF) || !body.closed {
		t.Fatal("partial deletion response accepted")
	}
}

func ExampleV5Service_DeleteRoutes() {
	s, _, _ := v5RouteDeleteFixture("example-key", "route-a,route-b", 200,
		strings.NewReader(`{"deleted":true,"route_ids":["route-a","route-b"]}`))
	result, err := s.DeleteRoutes("route-a", "route-b")
	if err != nil {
		panic(err)
	}
	fmt.Println(result.Deleted, result.RouteIDs)
	// Output: true [route-a route-b]
}
