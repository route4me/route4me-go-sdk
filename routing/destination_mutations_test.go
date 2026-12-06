package routing_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/routing"
)

func newDestinationMutationFixture(base, method, path, payload, response string) (*routing.V5Service, *routeGeometryFixture) {
	_, fixture := newRouteGeometryFixture(method, payload, response)
	var service *routing.V5Service
	if base == "" {
		service = routing.NewV5Service("synthetic +&key")
		base = routing.V5BaseURL
	} else {
		service = routing.NewV5ServiceWithOptions("synthetic +&key", 13*time.Second, base)
	}
	fixture.base, fixture.path = base, path
	fixture.query = url.Values{"api_key": {"synthetic +&key"}}
	service.Client.Client.Transport = fixture
	return service, fixture
}

func TestV5DestinationMutationsRequests(t *testing.T) {
	for _, method := range []string{http.MethodPut, http.MethodDelete} {
		for _, base := range []string{"", "https://destinations.invalid/prefix"} {
			t.Run(method+base, func(t *testing.T) {
				path := "/api/v5.0/route-destinations"
				if method == http.MethodDelete {
					path += "/9223372036854775807"
				}
				payload := `{"route_id":"synthetic \"\u0026+?route","route_destination_id":9223372036854775807,"is_visited":false}`
				service, fixture := newDestinationMutationFixture(base, method, path, payload, `{"route_destination_id":9223372036854775807}`)
				input := &routing.DestinationVisitRequest{RouteID: "synthetic \"&+?route", DestinationID: 9223372036854775807}
				before := *input
				client := service.Client.Client
				jar, _ := cookiejar.New(nil)
				client.Jar = jar
				redirects := 0
				client.CheckRedirect = func(*http.Request, []*http.Request) error { redirects++; return nil }
				policy := reflect.ValueOf(client.CheckRedirect).Pointer()
				var result *routing.DestinationMutationResult
				var err error
				if method == http.MethodPut {
					result, err = service.SetDestinationVisited(input)
				} else {
					result, err = service.DeleteDestination(input.DestinationID)
				}
				if err != nil || result == nil || result.ID.String() != "9223372036854775807" || fixture.calls != 1 || !fixture.body.closed || !reflect.DeepEqual(*input, before) {
					t.Fatalf("destination request changed: %v", err)
				}
				timeout := 13 * time.Second
				if base == "" {
					timeout = route4me.DefaultTimeout
				}
				if service.Client.Client != client || client.Transport != fixture || client.Timeout != timeout || client.Jar != jar || reflect.ValueOf(client.CheckRedirect).Pointer() != policy || redirects != 0 {
					t.Fatal("caller HTTP client changed")
				}
			})
		}
	}
	for _, visited := range []bool{false, true} {
		zero, decimal := json.Number("0"), json.Number("-0.000000000000000000123")
		input := &routing.DestinationVisitRequest{RouteID: "synthetic", DestinationID: 701, IsVisited: visited, Latitude: &zero, Longitude: &decimal}
		payload := fmt.Sprintf(`{"route_id":"synthetic","route_destination_id":701,"is_visited":%t,"lat":0,"lng":-0.000000000000000000123}`, visited)
		service, fixture := newDestinationMutationFixture("https://destinations.invalid", http.MethodPut, "/api/v5.0/route-destinations", payload, `{}`)
		if _, err := service.SetDestinationVisited(input); err != nil || fixture.calls != 1 || !fixture.body.closed || input.Latitude.String() != "0" || input.Longitude.String() != "-0.000000000000000000123" {
			t.Fatalf("explicit coordinate/visit fields changed: %v", err)
		}
	}
}

func TestV5DestinationMutationsResponses(t *testing.T) {
	for _, method := range []string{http.MethodPut, http.MethodDelete} {
		for _, body := range []string{
			`{"route_destination_id":9007199254740993,"route_id":"synthetic","member_id":"184467440737095516160","is_visited":false,"dst_lat":0,"dst_lng":-0.000000000000000000123,"EXT_FIELD_custom_data":"synthetic","unknown":{"wide":184467440737095516160}}`,
			`{"route_destination_id":"9007199254740993","is_visited":null,"dst_lat":null}`,
			`{}`,
		} {
			path := "/api/v5.0/route-destinations"
			if method == http.MethodDelete {
				path += "/701"
			}
			service, fixture := newDestinationMutationFixture("https://destinations.invalid", method, path, `{"route_id":"synthetic","route_destination_id":701,"is_visited":false}`, body)
			var got *routing.DestinationMutationResult
			var err error
			if method == http.MethodPut {
				got, err = service.SetDestinationVisited(&routing.DestinationVisitRequest{RouteID: "synthetic", DestinationID: 701})
			} else {
				got, err = service.DeleteDestination(701)
			}
			if err != nil || got == nil || string(got.Raw) != body || got.StatusCode != 200 || got.Header.Get("X-Synthetic") != "original" || fixture.calls != 1 || !fixture.body.closed {
				t.Fatalf("destination result changed: %v", err)
			}
			if strings.Contains(body, "EXT_FIELD_custom_data") {
				if got.ID.String() != "9007199254740993" || got.RouteID != "synthetic" || got.MemberID.String() != "184467440737095516160" || got.IsVisited == nil || *got.IsVisited || got.Latitude.String() != "0" || got.Longitude.String() != "-0.000000000000000000123" {
					t.Fatal("destination field precision/presence changed")
				}
			} else if got.IsVisited != nil || got.Latitude != nil {
				t.Fatal("null/absent fields inferred")
			}
			fixture.headers.Set("X-Synthetic", "changed")
			id := got.ID
			got.Raw[0] = ' '
			if got.Header.Get("X-Synthetic") != "original" || got.ID != id {
				t.Fatal("result aliases transport headers or mutable raw bytes")
			}
		}
	}
}

func TestV5DestinationMutationsErrors(t *testing.T) {
	for _, method := range []string{http.MethodPut, http.MethodDelete} {
		for _, failure := range []string{"transport", "read", "http-read", "201", "204", "302", "307", "308", "406", "500", "json", "null", "array", "trailing", "private-number"} {
			t.Run(method+failure, func(t *testing.T) {
				path := "/api/v5.0/route-destinations"
				if method == http.MethodDelete {
					path += "/701"
				}
				service, fixture := newDestinationMutationFixture("https://destinations.invalid", method, path, `{"route_id":"synthetic","route_destination_id":701,"is_visited":false}`, `{}`)
				fixture.headers.Set("Location", "https://must-not-follow.invalid")
				switch failure {
				case "transport":
					fixture.err = context.DeadlineExceeded
				case "read", "http-read":
					fixture.body.Reader = io.MultiReader(strings.NewReader("partial"), geometryReadFailure{})
					if failure == "http-read" {
						fixture.status = 500
					}
				case "json":
					fixture.body.Reader = strings.NewReader(`{"route_id":`)
				case "null":
					fixture.body.Reader = strings.NewReader(`null`)
				case "array":
					fixture.body.Reader = strings.NewReader(`[]`)
				case "trailing":
					fixture.body.Reader = strings.NewReader(`{} trailing`)
				case "private-number":
					fixture.body.Reader = strings.NewReader(`{"route_destination_id":"synthetic-private-number"}`)
				default:
					fmt.Sscan(failure, &fixture.status)
				}
				var err error
				if method == http.MethodPut {
					_, err = service.SetDestinationVisited(&routing.DestinationVisitRequest{RouteID: "synthetic", DestinationID: 701})
				} else {
					_, err = service.DeleteDestination(701)
				}
				if err == nil || fixture.calls != 1 || (failure != "transport" && !fixture.body.closed) || strings.Contains(err.Error(), "api_key") || strings.Contains(err.Error(), "synthetic-private") {
					t.Fatal("error, closure, privacy or one-request contract changed")
				}
				switch failure {
				case "transport":
					var timeout interface{ Timeout() bool }
					if !errors.Is(err, context.DeadlineExceeded) || !errors.As(err, &timeout) || !timeout.Timeout() || fixture.body.closed {
						t.Fatal("transport cause changed")
					}
				case "read", "http-read":
					if !errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, route4me.InvalidStatusCode) {
						t.Fatal("read error precedence changed")
					}
				case "json", "trailing":
					var syntax *json.SyntaxError
					if !errors.As(err, &syntax) {
						t.Fatal("JSON cause lost")
					}
				case "null", "array", "private-number":
				default:
					var httpError *routing.DestinationMutationHTTPError
					if !errors.As(err, &httpError) || !errors.Is(err, route4me.InvalidStatusCode) || httpError.StatusCode != fixture.status || string(httpError.Body) != `{}` || httpError.Header.Get("Location") == "" {
						t.Fatal("HTTP error body/status lost")
					}
					fixture.headers.Set("Location", "changed")
					if httpError.Header.Get("Location") == "changed" {
						t.Fatal("HTTP error headers alias transport storage")
					}
				}
			})
		}
	}
}

func TestV5DestinationMutationsValidation(t *testing.T) {
	service, fixture := newDestinationMutationFixture("https://destinations.invalid", http.MethodPut, "/api/v5.0/route-destinations", "", "")
	for _, id := range []int64{0, -1} {
		if _, err := service.DeleteDestination(id); err == nil {
			t.Fatal("invalid delete ID accepted")
		}
		if _, err := service.SetDestinationVisited(&routing.DestinationVisitRequest{RouteID: "synthetic", DestinationID: id}); err == nil {
			t.Fatal("invalid write ID accepted")
		}
	}
	for _, input := range []*routing.DestinationVisitRequest{nil, {DestinationID: 701}} {
		if _, err := service.SetDestinationVisited(input); err == nil {
			t.Fatal("missing route or input accepted")
		}
	}
	invalid := json.Number("synthetic-private-number")
	_, err := service.SetDestinationVisited(&routing.DestinationVisitRequest{RouteID: "synthetic", DestinationID: 701, Latitude: &invalid})
	if err == nil || strings.Contains(err.Error(), "private") || fixture.calls != 0 {
		t.Fatal("invalid JSON number reached transport or exposed its value")
	}
}

func ExampleV5Service_DeleteDestination() {
	// NewV5Service selects the WH modules base. The helper installs a strict
	// in-memory transport, so this example deletes no real destination.
	service, fixture := newDestinationMutationFixture("", http.MethodDelete, "/api/v5.0/route-destinations/701", "", `{"route_destination_id":701,"route_id":"synthetic-route"}`)
	result, err := service.DeleteDestination(701)
	if err != nil {
		fmt.Println(err)
		return
	}
	if fixture.calls != 1 || !fixture.body.closed {
		panic("unexpected synthetic destination request")
	}
	fmt.Println(result.ID, result.RouteID)
	// Output: 701 synthetic-route
}

func ExampleV5Service_SetDestinationVisited() {
	service, fixture := newDestinationMutationFixture("", http.MethodPut, "/api/v5.0/route-destinations", `{"route_id":"synthetic-route","route_destination_id":701,"is_visited":false,"lat":0,"lng":0}`, `{"route_destination_id":701,"is_visited":false,"dst_lat":0,"dst_lng":0}`)
	zero := json.Number("0")
	result, err := service.SetDestinationVisited(&routing.DestinationVisitRequest{RouteID: "synthetic-route", DestinationID: 701, IsVisited: false, Latitude: &zero, Longitude: &zero})
	if err != nil {
		fmt.Println(err)
		return
	}
	if fixture.calls != 1 || !fixture.body.closed {
		panic("unexpected synthetic destination request")
	}
	fmt.Println(result.ID, *result.IsVisited, result.Latitude, result.Longitude)
	// Output: 701 false 0 0
}
