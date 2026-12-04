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

func newStopStatusFixture(base, wantPayload string, code int, response string) (*routing.RouteStatusService, *int, *routeStatusBody) {
	service := routing.NewRouteStatusService("synthetic +/%")
	if base == "" {
		base = "https://wh.route4me.com/modules"
	} else {
		service = routing.NewRouteStatusServiceWithOptions("synthetic +/%", route4me.DefaultTimeout, base)
	}
	calls := 0
	body := &routeStatusBody{Reader: strings.NewReader(response)}
	service.Client.Client.Transport = calendarTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Body == nil {
			return nil, errors.New("missing stop status body")
		}
		defer req.Body.Close()
		payload, err := io.ReadAll(req.Body)
		if err != nil || string(payload) != wantPayload || calls != 1 || req.Method != http.MethodPost ||
			req.URL.Scheme+"://"+req.URL.Host+req.URL.EscapedPath() != base+"/api/v5.0/route-stop-status" ||
			!reflect.DeepEqual(req.URL.Query(), url.Values{"api_key": {"synthetic +/%"}}) || req.Header.Get("Content-Type") != "application/json" {
			return nil, errors.New("unexpected stop status request")
		}
		header := http.Header{}
		if code == http.StatusTemporaryRedirect {
			header.Set("Location", "/should-not-replay")
		}
		return &http.Response{StatusCode: code, Header: header, Body: body, Request: req}, nil
	})
	return service, &calls, body
}

func TestRouteStatusSetStops(t *testing.T) {
	const payload = `{"destination_ids":[9007199254740993,21,21],"status":"Completed"}`
	for _, base := range []string{"", "https://example.invalid/custom"} {
		service, calls, body := newStopStatusFixture(base, payload, http.StatusOK, `{"status":true,"status_code":0,"is_success_status_code":false}`)
		ids := []int64{9007199254740993, 21, 21}
		got, err := service.SetStopStatus(ids, "Completed")
		if err != nil || got == nil || !got.Status || got.StatusCode == nil || *got.StatusCode != 0 || got.IsSuccessStatusCode || !body.closed || *calls != 1 || !reflect.DeepEqual(ids, []int64{9007199254740993, 21, 21}) {
			t.Fatalf("stop status = %v, %v (calls %d)", got, err, *calls)
		}
	}
}

func TestRouteStatusSetStopsErrors(t *testing.T) {
	const payload = `{"destination_ids":[1],"status":"Empty"}`
	for _, tc := range []struct {
		code  int
		reply string
	}{
		{http.StatusUnprocessableEntity, "rejected"}, {http.StatusTemporaryRedirect, "redirect"},
		{http.StatusOK, "null"}, {http.StatusOK, "{} trailing"},
	} {
		service, calls, body := newStopStatusFixture("https://example.invalid", payload, tc.code, tc.reply)
		got, err := service.SetStopStatus([]int64{1}, "Empty")
		if err == nil || got != nil || *calls != 1 || !body.closed {
			t.Fatalf("unexpected response %v, %v", got, err)
		}
		if tc.code != http.StatusOK {
			var e *routing.RouteStatusHTTPError
			if !errors.Is(err, route4me.InvalidStatusCode) || !errors.As(err, &e) || e.StatusCode != tc.code || string(e.Body) != tc.reply {
				t.Fatal("HTTP status or body lost")
			}
		}
	}
	service, calls, body := newStopStatusFixture("https://example.invalid", payload, http.StatusOK, "")
	for _, ids := range [][]int64{nil, {}} {
		if _, err := service.SetStopStatus(ids, "Failed"); err == nil {
			t.Fatal("empty destination list accepted")
		}
	}
	if _, err := service.SetStopStatus([]int64{1}, ""); err == nil || *calls != 0 {
		t.Fatal("invalid input sent a request")
	}
	body.Reader = routeStatusBrokenBody{}
	if _, err := service.SetStopStatus([]int64{1}, "Empty"); !errors.Is(err, io.ErrUnexpectedEOF) || !body.closed {
		t.Fatalf("body read error = %v", err)
	}
	cause := errors.New("synthetic transport failure")
	service.Client.Client.Transport = calendarTransport(func(req *http.Request) (*http.Response, error) {
		req.Body.Close()
		return nil, cause
	})
	if _, err := service.SetStopStatus([]int64{1}, "Empty"); !errors.Is(err, cause) || strings.Contains(err.Error(), "api_key") {
		t.Fatalf("unexpected transport error %v", err)
	}
}

func ExampleRouteStatusService_SetStopStatus() {
	service, _, _ := newStopStatusFixture("", `{"destination_ids":[42,43],"status":"Completed"}`, http.StatusOK, `{"status":true}`)
	result, err := service.SetStopStatus([]int64{42, 43}, "Completed")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(result.Status)
	// Output: true
}
