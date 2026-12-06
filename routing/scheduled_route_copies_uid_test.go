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
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/routing"
)

func newCopiesUIDFixture(payload, response string) (*routing.RecurringRoutesService, *routeGeometryFixture) {
	_, fixture := newRouteGeometryFixture(http.MethodPost, payload, response)
	fixture.path = "/api/v5.0/recurring-routes/scheduled-routes/get-copies"
	fixture.query = url.Values{"api_key": {"synthetic +&key"}}
	service := routing.NewRecurringRoutesServiceWithOptions("synthetic +&key", 11*time.Second, fixture.base)
	service.Client.Client.Transport = fixture
	return service, fixture
}

func TestRecurringRoutesCopiesUIDRequests(t *testing.T) {
	for _, base := range []string{routing.RecurringRoutesBaseURL, "https://copies.invalid/prefix"} {
		for _, tc := range []struct {
			id, uid, date, payload string
		}{
			{"", "", "", `{"route_id":"","schedule_uid":"","route_date":""}`},
			{"route-a", "uid-b", "2030-01-02", `{"route_id":"route-a","schedule_uid":"uid-b","route_date":"2030-01-02"}`},
			{"r+&?雪", " uid\" ", " unparsed ", `{"route_id":"r+\u0026?雪","schedule_uid":" uid\" ","route_date":" unparsed "}`},
		} {
			service, fixture := newCopiesUIDFixture(tc.payload, `{"future":9007199254740993}`)
			service.Client.BaseURL, fixture.base = base, base
			client := service.Client.Client
			redirects := 0
			client.CheckRedirect = func(*http.Request, []*http.Request) error { redirects++; return nil }
			policy := reflect.ValueOf(client.CheckRedirect).Pointer()
			result, err := service.GetScheduledRouteCopiesByUID(tc.id, tc.uid, tc.date)
			if err != nil || result == nil || fixture.calls != 1 || !fixture.body.closed || string(result.Body) != `{"future":9007199254740993}` {
				t.Fatal("UID copy request changed", err)
			}
			result.Headers.Set("X-Synthetic", "changed")
			if fixture.headers.Get("X-Synthetic") != "original" || service.Client.Client != client || client.Transport != fixture || client.Timeout != 11*time.Second || reflect.ValueOf(client.CheckRedirect).Pointer() != policy || redirects != 0 {
				t.Fatal("UID copy request changed shared client or header ownership")
			}
		}
	}
	if routing.NewRecurringRoutesService("synthetic").Client.BaseURL != routing.RecurringRoutesBaseURL {
		t.Fatal("default recurring route host changed")
	}
}

func TestRecurringRoutesCopiesUIDResponses(t *testing.T) {
	for _, status := range []int{200, 201, 202, 204} {
		for _, body := range []string{"", `null`, `[]`, `{}`, `{"errors":["synthetic"],"future":9007199254740993}`, "opaque\x00bytes"} {
			service, fixture := newCopiesUIDFixture(`{"route_id":"","schedule_uid":"","route_date":""}`, body)
			fixture.status = status
			result, err := service.GetScheduledRouteCopiesByUID("", "", "")
			if err != nil || result == nil || result.StatusCode != status || string(result.Body) != body || !fixture.body.closed {
				t.Fatal("raw UID copy response changed", err)
			}
		}
	}
}

func TestRecurringRoutesCopiesUIDErrors(t *testing.T) {
	for _, status := range []int{203, 205, 299, 301, 302, 303, 307, 308, 400, 500} {
		service, fixture := newCopiesUIDFixture(`{"route_id":"","schedule_uid":"","route_date":""}`, "partial")
		fixture.status = status
		fixture.headers.Set("Location", "https://elsewhere.invalid/copies")
		result, err := service.GetScheduledRouteCopiesByUID("", "", "")
		if !errors.Is(err, route4me.InvalidStatusCode) || result == nil || result.StatusCode != status || string(result.Body) != "partial" || fixture.calls != 1 || !fixture.body.closed {
			t.Fatal("unexpected status or redirect accepted")
		}
	}
	for _, status := range []int{200, 500} {
		service, fixture := newCopiesUIDFixture(`{"route_id":"","schedule_uid":"","route_date":""}`, "partial")
		fixture.status = status
		fixture.body.Reader = io.MultiReader(fixture.body.Reader, routeCustomDataReadFailure{})
		result, err := service.GetScheduledRouteCopiesByUID("", "", "")
		if !errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, route4me.InvalidStatusCode) || result == nil || string(result.Body) != "partial" || !fixture.body.closed {
			t.Fatal("partial body or read error precedence changed")
		}
	}
	service, fixture := newCopiesUIDFixture(`{"route_id":"","schedule_uid":"","route_date":""}`, "")
	failure := errors.New("synthetic credential-bearing transport error")
	fixture.err = failure
	result, err := service.GetScheduledRouteCopiesByUID("", "", "")
	if result != nil || !errors.Is(err, failure) || strings.Contains(err.Error(), "credential") || fixture.calls != 1 {
		t.Fatal("transport error propagation changed")
	}
	service.Client.BaseURL = "://invalid"
	fixture.calls = 0
	if result, err = service.GetScheduledRouteCopiesByUID("", "", ""); result != nil || err == nil || fixture.calls != 0 {
		t.Fatal("invalid URL reached transport")
	}
}

func ExampleRecurringRoutesService_GetScheduledRouteCopiesByUID() {
	service, _ := newCopiesUIDFixture(`{"route_id":"route-a","schedule_uid":"uid-b","route_date":"2030-01-02"}`, `{"synthetic":true}`)
	response, err := service.GetScheduledRouteCopiesByUID("route-a", "uid-b", "2030-01-02")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(response.StatusCode, string(response.Body))
	// Output: 200 {"synthetic":true}
}
