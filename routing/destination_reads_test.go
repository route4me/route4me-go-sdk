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

type destinationReadCase struct {
	name, path string
	query      url.Values
	read       func(*routing.V5Service) ([]byte, error)
}

func destinationReadCases() []destinationReadCase {
	return []destinationReadCase{
		{"item", "/9223372036854775807", nil, func(s *routing.V5Service) ([]byte, error) {
			r, e := s.GetDestination(9223372036854775807)
			if e != nil {
				return nil, e
			}
			return r.Raw, nil
		}},
		{"label", "/sorting", url.Values{"label_code": {"label +&/?雪"}}, func(s *routing.V5Service) ([]byte, error) {
			r, e := s.GetDestinationByLabelCode("label +&/?雪")
			if e != nil {
				return nil, e
			}
			return r.Raw, nil
		}},
		{"columns", "/columns", url.Values{"columns_configurator_key": {"grid +&/?雪"}}, func(s *routing.V5Service) ([]byte, error) {
			r, e := s.GetDestinationColumns("grid +&/?雪")
			if e != nil {
				return nil, e
			}
			return r.Raw, nil
		}},
		{"fields", "/list/fields", nil, func(s *routing.V5Service) ([]byte, error) {
			r, e := s.GetDestinationFields()
			if e != nil {
				return nil, e
			}
			return r.Raw, nil
		}},
		{"order", "/order/order%2F%3F%23%25%E9%9B%AA", nil, func(s *routing.V5Service) ([]byte, error) {
			r, e := s.GetDestinationsByOrder("order/?#%雪")
			if e != nil {
				return nil, e
			}
			return r.Raw, nil
		}},
	}
}

func newDestinationReadFixture(base string, tc destinationReadCase, body string) (*routing.V5Service, *routeGeometryFixture) {
	service, fixture := newDestinationMutationFixture(base, http.MethodGet, "", "", body)
	path := "/api/v5.0/route-destinations" + tc.path
	fixture.path, _ = url.PathUnescape(path)
	for key, values := range tc.query {
		fixture.query[key] = append([]string(nil), values...)
	}
	baseURL, _ := url.Parse(fixture.base)
	service.Client.Client.Transport = calendarTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.EscapedPath() != baseURL.EscapedPath()+path {
			return nil, errors.New("unexpected synthetic escaped destination path")
		}
		return fixture.RoundTrip(req)
	})
	return service, fixture
}

func TestV5DestinationReadsRequests(t *testing.T) {
	for _, tc := range destinationReadCases() {
		for _, base := range []string{"", "https://destinations.invalid/prefix"} {
			t.Run(tc.name+base, func(t *testing.T) {
				service, fixture := newDestinationReadFixture(base, tc, " \n{\"unknown\":9007199254740993}\n")
				client := service.Client.Client
				transport := reflect.ValueOf(client.Transport).Pointer()
				jar, _ := cookiejar.New(nil)
				client.Jar = jar
				redirects := 0
				client.CheckRedirect = func(*http.Request, []*http.Request) error { redirects++; return nil }
				policy := reflect.ValueOf(client.CheckRedirect).Pointer()
				raw, err := tc.read(service)
				if err != nil || string(raw) != " \n{\"unknown\":9007199254740993}\n" || fixture.calls != 1 || !fixture.body.closed {
					t.Fatalf("destination read changed: %v", err)
				}
				timeout := 13 * time.Second
				if base == "" {
					timeout = route4me.DefaultTimeout
				}
				if service.Client.Client != client || reflect.ValueOf(client.Transport).Pointer() != transport || client.Timeout != timeout || client.Jar != jar || reflect.ValueOf(client.CheckRedirect).Pointer() != policy || redirects != 0 {
					t.Fatal("caller client changed")
				}
			})
		}
	}
}

func TestV5DestinationReadsResponses(t *testing.T) {
	cases := destinationReadCases()
	body := `{"route_destination_id":"9007199254740993","destination_name":"Synthetic","is_visited":"0","is_departed":false,"custom_fields":{"n":184467440737095516160},"notes":[],"extra":true}`
	s, f := newDestinationReadFixture("", cases[0], body)
	item, err := s.GetDestination(9223372036854775807)
	if err != nil || item.ID.String() != "9007199254740993" || item.Name != "Synthetic" || string(item.IsVisited) != `"0"` || string(item.IsDeparted) != "false" || string(item.Notes) != "[]" || string(item.Raw) != body || !f.body.closed {
		t.Fatalf("resource changed: %v", err)
	}
	item.Raw[0] = ' '
	if item.Name != "Synthetic" || string(item.IsVisited) != `"0"` {
		t.Fatal("decoded resource aliases raw bytes")
	}
	body = `{"destination_id":9007199254740993,"destination_uuid":"synthetic","scheduled_for":"184467440737095516160","sequence_no":0,"member_id":null,"route_name":"Synthetic","label_code":"label","extra":false}`
	s, _ = newDestinationReadFixture("", cases[1], body)
	label, err := s.GetDestinationByLabelCode("label +&/?雪")
	if err != nil || label.ID.String() != "9007199254740993" || label.ScheduledFor.String() != "184467440737095516160" || label.SequenceNo.String() != "0" || label.MemberID != nil || label.UUID != "synthetic" || string(label.Raw) != body {
		t.Fatalf("label result changed: %v", err)
	}
	body = `{"categories":[{"category":"Synthetic","columns":[{"id":"name","title":"Name"}]}],"order":["name","id","name"],"default_order":[],"extra":1}`
	s, _ = newDestinationReadFixture("", cases[2], body)
	columns, err := s.GetDestinationColumns("grid +&/?雪")
	if err != nil || len(columns.Categories) != 1 || columns.Categories[0].Columns[0].ID != "name" || !reflect.DeepEqual(columns.Order, []string{"name", "id", "name"}) || columns.DefaultOrder == nil || string(columns.Raw) != body {
		t.Fatalf("columns changed: %v", err)
	}
	body = `{"fields":[{"label":"Name","value":"destination_name","kind":"field","type":"string"}],"extra":1}`
	s, _ = newDestinationReadFixture("", cases[3], body)
	fields, err := s.GetDestinationFields()
	if err != nil || len(fields.Fields) != 1 || fields.Fields[0].Value != "destination_name" || fields.Fields[0].Kind != "field" || fields.Fields[0].Type != "string" || string(fields.Raw) != body {
		t.Fatalf("fields changed: %v", err)
	}
	body = `{"items":[{"route_destination_id":9007199254740993,"is_visited":true},{"route_destination_id":"9007199254740995","is_visited":"1"}],"unknown":{"n":184467440737095516160}}`
	s, _ = newDestinationReadFixture("", cases[4], body)
	items, err := s.GetDestinationsByOrder("order/?#%雪")
	if err != nil || len(items.Items) != 2 || items.Items[0].ID.String() != "9007199254740993" || items.Items[1].ID.String() != "9007199254740995" || string(items.Raw) != body {
		t.Fatalf("order destinations changed: %v", err)
	}
	for _, empty := range []string{`{}`, `{"items":null,"fields":null,"order":null}`, `{"items":[],"fields":[],"order":[]}`} {
		present := strings.Contains(empty, "[]")
		s, _ = newDestinationReadFixture("", cases[4], empty)
		items, err = s.GetDestinationsByOrder("order/?#%雪")
		if err != nil || (items.Items != nil) != present {
			t.Fatal("empty/null items changed")
		}
		s, _ = newDestinationReadFixture("", cases[3], empty)
		fields, err = s.GetDestinationFields()
		if err != nil || (fields.Fields != nil) != present {
			t.Fatal("empty/null fields changed")
		}
		s, _ = newDestinationReadFixture("", cases[2], empty)
		columns, err = s.GetDestinationColumns("grid +&/?雪")
		if err != nil || (columns.Order != nil) != present {
			t.Fatal("empty/null order changed")
		}
	}
}

func TestV5DestinationReadsErrors(t *testing.T) {
	for _, tc := range destinationReadCases() {
		for _, failure := range []string{"transport", "read", "http-read", "302", "307", "404", "500", "null", "array", "json", "trailing"} {
			t.Run(tc.name+failure, func(t *testing.T) {
				s, f := newDestinationReadFixture("", tc, `{}`)
				f.headers.Set("Location", "https://must-not-follow.invalid")
				switch failure {
				case "transport":
					f.err = context.DeadlineExceeded
				case "read", "http-read":
					f.body.Reader = io.MultiReader(strings.NewReader("partial"), geometryReadFailure{})
					if failure == "http-read" {
						f.status = 500
					}
				case "null":
					f.body.Reader = strings.NewReader("null")
				case "array":
					f.body.Reader = strings.NewReader("[]")
				case "json":
					f.body.Reader = strings.NewReader("{")
				case "trailing":
					f.body.Reader = strings.NewReader("{} trailing")
				default:
					fmt.Sscan(failure, &f.status)
				}
				raw, err := tc.read(s)
				if err == nil || raw != nil || f.calls != 1 || (failure != "transport" && !f.body.closed) || strings.Contains(err.Error(), "api_key") {
					t.Fatal("error/closure/privacy changed")
				}
				switch failure {
				case "transport":
					var timeout interface{ Timeout() bool }
					if !errors.Is(err, context.DeadlineExceeded) || !errors.As(err, &timeout) || !timeout.Timeout() {
						t.Fatal("transport cause lost")
					}
				case "read", "http-read":
					if !errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, route4me.InvalidStatusCode) {
						t.Fatal("read cause/precedence lost")
					}
				case "json", "trailing":
					var syntax *json.SyntaxError
					if !errors.As(err, &syntax) {
						t.Fatal("JSON cause lost")
					}
				case "null", "array":
				default:
					if !errors.Is(err, route4me.InvalidStatusCode) {
						t.Fatal("HTTP status cause lost")
					}
				}
			})
		}
	}
	s, f := newDestinationReadFixture("", destinationReadCases()[0], `{"route_destination_id":"synthetic-private"}`)
	if _, err := s.GetDestination(9223372036854775807); err == nil || strings.Contains(err.Error(), "synthetic-private") || !f.body.closed {
		t.Fatal("decode value exposed or body not closed")
	}
}

func TestV5DestinationReadsValidation(t *testing.T) {
	s, f := newDestinationReadFixture("", destinationReadCases()[0], `{}`)
	for _, id := range []int64{0, -1} {
		if _, err := s.GetDestination(id); err == nil {
			t.Fatal("invalid ID accepted")
		}
	}
	if _, err := s.GetDestinationByLabelCode(""); err == nil {
		t.Fatal("empty label accepted")
	}
	if _, err := s.GetDestinationColumns(""); err == nil {
		t.Fatal("empty key accepted")
	}
	for _, id := range []string{"", ".", ".."} {
		if _, err := s.GetDestinationsByOrder(id); err == nil {
			t.Fatal("invalid order ID accepted")
		}
	}
	if f.calls != 0 {
		t.Fatal("invalid input reached transport")
	}
}

func ExampleV5Service_GetDestination() {
	// The helper configures the public v5 service and a strict in-memory
	// transport. No provider request or real destination is used.
	s, _ := newDestinationReadFixture("", destinationReadCases()[0], `{"route_destination_id":701,"destination_name":"Synthetic"}`)
	r, err := s.GetDestination(9223372036854775807)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(r.ID, r.Name)
	// Output: 701 Synthetic
}

func ExampleV5Service_GetDestinationByLabelCode() {
	s, _ := newDestinationReadFixture("", destinationReadCases()[1], `{"destination_id":701,"route_name":"Synthetic"}`)
	r, err := s.GetDestinationByLabelCode("label +&/?雪")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(r.ID, r.RouteName)
	// Output: 701 Synthetic
}

func ExampleV5Service_GetDestinationColumns() {
	s, _ := newDestinationReadFixture("", destinationReadCases()[2], `{"order":["destination_name","route_destination_id"]}`)
	r, err := s.GetDestinationColumns("grid +&/?雪")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(r.Order)
	// Output: [destination_name route_destination_id]
}

func ExampleV5Service_GetDestinationFields() {
	s, _ := newDestinationReadFixture("", destinationReadCases()[3], `{"fields":[{"value":"destination_name","type":"string"}]}`)
	r, err := s.GetDestinationFields()
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, field := range r.Fields {
		fmt.Println(field.Value, field.Type)
	}
	// Output: destination_name string
}

func ExampleV5Service_GetDestinationsByOrder() {
	s, _ := newDestinationReadFixture("", destinationReadCases()[4], `{"items":[{"route_destination_id":701,"destination_name":"Synthetic"}]}`)
	r, err := s.GetDestinationsByOrder("order/?#%雪")
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, item := range r.Items {
		fmt.Println(item.ID, item.Name)
	}
	// Output: 701 Synthetic
}
