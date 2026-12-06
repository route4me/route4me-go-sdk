package routing_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/routing"
)

type renameRouteFixture struct {
	base, id, name string
	status, calls  int
	body           *routeCustomDataBody
	failure        error
	headers        http.Header
}

func (fixture *renameRouteFixture) RoundTrip(request *http.Request) (*http.Response, error) {
	fixture.calls++
	if fixture.calls != 1 || request.Method != http.MethodPost || request.URL.Scheme+"://"+request.URL.Host+request.URL.Path != fixture.base+"/actions/route/rename_route.php" || request.URL.Fragment != "" ||
		!reflect.DeepEqual(request.URL.Query(), url.Values{"api_key": {"synthetic +&? key"}, "format": {"json"}}) || request.Header.Get("Authorization") != "" || request.Body == nil || request.GetBody != nil {
		return nil, errors.New("unexpected synthetic rename request")
	}
	defer request.Body.Close()
	body, err := io.ReadAll(request.Body)
	if err != nil || request.ContentLength != int64(len(body)) {
		return nil, errors.New("rename body length changed")
	}
	media, params, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
	if err != nil || media != "application/x-www-form-urlencoded" || params["charset"] != "UTF-8" {
		return nil, errors.New("rename form content type changed")
	}
	form, err := url.ParseQuery(string(body))
	if err != nil || !reflect.DeepEqual(form, url.Values{"route_id": {fixture.id}, "route_name": {fixture.name}}) {
		return nil, errors.New("rename fields changed")
	}
	if fixture.failure != nil {
		return nil, fixture.failure
	}
	return &http.Response{StatusCode: fixture.status, Header: fixture.headers, Body: fixture.body, Request: request}, nil
}

func newRenameRouteFixture(base, id, name, response string) (*routing.Service, *renameRouteFixture) {
	fixture := &renameRouteFixture{base: base, id: id, name: name, status: 200, body: &routeCustomDataBody{Reader: strings.NewReader(response)}, headers: http.Header{"X-Synthetic": {"retained"}, "Location": {"https://elsewhere.invalid/rename"}}}
	client := route4me.NewClientWithOptions("synthetic +&? key", 17*time.Second, base)
	client.Client.Transport = fixture
	return &routing.Service{Client: client}, fixture
}

func TestRenameRouteRequests(t *testing.T) {
	for _, base := range []string{"https://api.route4me.com", "https://rename.invalid/prefix"} {
		for _, tc := range [][2]string{{"", ""}, {"route-a", "New name"}, {"id+&/?=雪", " name\"\n&=+雪 "}} {
			service, fixture := newRenameRouteFixture(base, tc[0], tc[1], `{"success":true,"error":null}`)
			client := service.Client.Client
			policy := errors.New("original redirect policy")
			redirects := 0
			client.CheckRedirect = func(*http.Request, []*http.Request) error { redirects++; return policy }
			result, err := service.RenameRoute(tc[0], tc[1])
			if err != nil || result == nil || result.Success == nil || !*result.Success || result.Error != nil || fixture.calls != 1 || fixture.body.closed != 1 || redirects != 0 || client.CheckRedirect(nil, nil) != policy || redirects != 1 {
				t.Fatal("rename request or redirect policy changed", err)
			}
			result.Headers.Set("X-Synthetic", "changed")
			if fixture.headers.Get("X-Synthetic") != "retained" || service.Client.Client != client || client.Transport != fixture || client.Timeout != 17*time.Second || service.Client.BaseURL != base {
				t.Fatal("rename mutated shared response headers or client")
			}
		}
	}
}

func TestRenameRouteResponses(t *testing.T) {
	for _, status := range []int{200, 201, 202, 299} {
		for _, body := range []string{`{}`, `{"success":null,"error":null}`, `{"success":false,"error":"declined"}`, `{"success":true,"error":"","future":9007199254740993}`} {
			service, fixture := newRenameRouteFixture("https://rename.invalid", "r", "n", body)
			fixture.status = status
			result, err := service.RenameRoute("r", "n")
			if err != nil || result == nil || string(result.Body) != body || result.StatusCode != status || fixture.body.closed != 1 {
				t.Fatal("rename acknowledgment or raw metadata changed")
			}
			if strings.Contains(body, `"success":false`) && (result.Success == nil || *result.Success || result.Error == nil || *result.Error != "declined") {
				t.Fatal("false acknowledgment changed")
			}
			if strings.Contains(body, `"success":true`) && (result.Success == nil || !*result.Success || result.Error == nil || *result.Error != "") {
				t.Fatal("explicit empty acknowledgment field changed")
			}
		}
	}
	for _, body := range []string{"", `null`, `[]`, `true`, `{`, `{} {}`, `{"success":1}`, `{"error":{}}`} {
		service, fixture := newRenameRouteFixture("https://rename.invalid", "r", "n", body)
		result, err := service.RenameRoute("r", "n")
		if err == nil || result == nil || string(result.Body) != body || fixture.body.closed != 1 {
			t.Fatal("invalid acknowledgment accepted or body lost")
		}
	}
}

func TestRenameRouteErrors(t *testing.T) {
	for _, status := range []int{301, 302, 303, 307, 308, 400, 404, 500} {
		service, fixture := newRenameRouteFixture("https://rename.invalid", "r", "n", "partial")
		fixture.status = status
		result, err := service.RenameRoute("r", "n")
		if !errors.Is(err, route4me.InvalidStatusCode) || result == nil || result.StatusCode != status || string(result.Body) != "partial" || fixture.calls != 1 || fixture.body.closed != 1 || strings.Contains(err.Error(), "partial") {
			t.Fatal("rename status/redirect handling changed")
		}
	}
	for _, status := range []int{200, 500} {
		service, fixture := newRenameRouteFixture("https://rename.invalid", "r", "n", "partial")
		fixture.status = status
		fixture.body.Reader = io.MultiReader(fixture.body.Reader, routeCustomDataReadFailure{})
		result, err := service.RenameRoute("r", "n")
		if !errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, route4me.InvalidStatusCode) || result == nil || string(result.Body) != "partial" || fixture.body.closed != 1 {
			t.Fatal("rename read error precedence or partial bytes lost")
		}
	}
	service, fixture := newRenameRouteFixture("https://rename.invalid", "r", "n", `{}`)
	fixture.failure = context.DeadlineExceeded
	result, err := service.RenameRoute("r", "n")
	if result != nil || !errors.Is(err, context.DeadlineExceeded) || fixture.calls != 1 || strings.Contains(err.Error(), "api_key") || strings.Contains(err.Error(), "synthetic") {
		t.Fatal("rename transport cause lost or leaked")
	}
	service, fixture = newRenameRouteFixture(":synthetic-invalid", "r", "n", `{}`)
	if result, err := service.RenameRoute("r", "n"); result != nil || err == nil || fixture.calls != 0 || strings.Contains(err.Error(), "synthetic") {
		t.Fatal("invalid URL reached transport or leaked")
	}
}

func ExampleService_RenameRoute() {
	service, _ := newRenameRouteFixture("https://api.route4me.com", "route-a", "Afternoon", `{"success":true,"error":null}`)
	result, err := service.RenameRoute("route-a", "Afternoon")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(*result.Success)
	// Output: true
}
