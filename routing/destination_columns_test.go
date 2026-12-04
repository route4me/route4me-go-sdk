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

func columnOrderFixture(want string, code int, reply string) (*routing.V5Service, *routeStatusBody, *int) {
	s := routing.NewV5ServiceWithOptions("synthetic +/%", 0, "https://example.invalid/custom")
	body := &routeStatusBody{Reader: strings.NewReader(reply)}
	calls := 0
	s.Client.Client.Transport = calendarTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		defer req.Body.Close()
		data, err := io.ReadAll(req.Body)
		if err != nil || string(data) != want || req.Method != http.MethodPut ||
			req.URL.Scheme+"://"+req.URL.Host+req.URL.Path != "https://example.invalid/custom/api/v5.0/route-destinations/columns" ||
			!reflect.DeepEqual(req.URL.Query(), url.Values{"api_key": {"synthetic +/%"}}) ||
			req.Header.Get("Content-Type") != "application/json" || req.Header.Get("Accept") != "application/json" {
			return nil, errors.New("unexpected destination column request")
		}
		return &http.Response{StatusCode: code, Header: http.Header{"Location": {"/follow-up"}}, Body: body, Request: req}, nil
	})
	return s, body, &calls
}

func TestDestinationColumnOrder(t *testing.T) {
	input := []string{"alias", "id", "alias"}
	service, body, calls := columnOrderFixture(`{"columns_configurator_key":"a +/雪","order":["alias","id","alias"]}`,
		http.StatusOK, `{"order":["id","alias"],"extra":true}`)
	got, err := service.EditDestinationColumns("a +/雪", input)
	if err != nil || !reflect.DeepEqual(got, []string{"id", "alias"}) || *calls != 1 || !body.closed ||
		!reflect.DeepEqual(input, []string{"alias", "id", "alias"}) {
		t.Fatalf("updated order %v, error %v, calls %d", got, err, *calls)
	}
	service, _, _ = columnOrderFixture(`{"columns_configurator_key":"grid","order":[]}`, http.StatusOK, `{"order":[]}`)
	if got, err := service.EditDestinationColumns("grid", []string{}); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("empty order %v, %v", got, err)
	}
}

func TestDestinationColumnOrderErrors(t *testing.T) {
	const payload = `{"columns_configurator_key":"grid","order":["alias"]}`
	for _, tc := range []struct {
		code int
		body string
	}{
		{307, "redirect"}, {422, "rejected"}, {200, "{}"}, {200, `{"order":null}`}, {200, "{"},
	} {
		service, body, calls := columnOrderFixture(payload, tc.code, tc.body)
		got, err := service.EditDestinationColumns("grid", []string{"alias"})
		if err == nil || got != nil || *calls != 1 || !body.closed || errors.Is(err, route4me.InvalidStatusCode) != (tc.code != 200) {
			t.Fatalf("status %d returned %v, %v, calls %d", tc.code, got, err, *calls)
		}
	}
	service, _, calls := columnOrderFixture(payload, 200, "")
	if _, err := service.EditDestinationColumns("", []string{}); err == nil {
		t.Fatal("accepted missing configuration key")
	}
	if _, err := service.EditDestinationColumns("grid", nil); err == nil || *calls != 0 {
		t.Fatal("invalid input sent a request")
	}
	failure := errors.New("synthetic transport error")
	service.Client.Client.Transport = calendarTransport(func(req *http.Request) (*http.Response, error) {
		req.Body.Close()
		return nil, failure
	})
	if _, err := service.EditDestinationColumns("grid", []string{"alias"}); !errors.Is(err, failure) || strings.Contains(err.Error(), "api_key") {
		t.Fatalf("unexpected transport error %v", err)
	}
}

func ExampleV5Service_EditDestinationColumns() {
	service, _, _ := columnOrderFixture(`{"columns_configurator_key":"driver","order":["destination_alias","route_destination_id"]}`,
		http.StatusOK, `{"order":["destination_alias","route_destination_id"]}`)
	order, err := service.EditDestinationColumns("driver", []string{"destination_alias", "route_destination_id"})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(order)
	// Output: [destination_alias route_destination_id]
}
