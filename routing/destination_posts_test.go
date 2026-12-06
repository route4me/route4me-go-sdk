package routing_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/routing"
)

type destinationPostFixture struct {
	base, path, payload string
	status, calls       int
	body                *noteFileReader
	err                 error
}

func (fixture *destinationPostFixture) RoundTrip(request *http.Request) (*http.Response, error) {
	fixture.calls++
	if fixture.calls != 1 || request.Method != http.MethodPost || request.URL.Scheme+"://"+request.URL.Host+request.URL.Path != fixture.base+"/api/v5.0/route-destinations"+fixture.path || request.URL.Fragment != "" ||
		!reflect.DeepEqual(request.URL.Query(), url.Values{"api_key": {"synthetic +&key"}}) || request.Header.Get("Accept") != "application/json" || request.Header.Get("Content-Type") != "application/json" || request.Header.Get("Authorization") != "" || request.Body == nil {
		return nil, errors.New("unexpected synthetic destination POST")
	}
	defer request.Body.Close()
	payload, err := io.ReadAll(request.Body)
	if err != nil || string(payload) != fixture.payload || request.ContentLength != int64(len(payload)) {
		return nil, errors.New("destination POST body changed")
	}
	if fixture.err != nil {
		return nil, fixture.err
	}
	return &http.Response{StatusCode: fixture.status, Header: http.Header{"Location": {"https://elsewhere.invalid/next"}}, Body: fixture.body, Request: request}, nil
}

func newDestinationPostFixture(base, path, payload, response string) (*routing.V5Service, *destinationPostFixture) {
	service := routing.NewV5Service("synthetic +&key")
	if base != "" {
		service = routing.NewV5ServiceWithOptions("synthetic +&key", 13*time.Second, base)
	}
	fixture := &destinationPostFixture{base: service.Client.BaseURL, path: path, payload: payload, status: 200, body: &noteFileReader{Reader: strings.NewReader(response)}}
	service.Client.Client.Transport = fixture
	return service, fixture
}

func callDestinationPost(service *routing.V5Service, sequence bool) (json.RawMessage, error) {
	if sequence {
		result, err := service.GetDestinationSequence([]routing.DestinationSequenceCoordinate{{}})
		if err != nil {
			return nil, err
		}
		return result.Raw, nil
	}
	result, err := service.GetDestinationsList(json.RawMessage(`{"filters":{}}`))
	if err != nil {
		return nil, err
	}
	return result.Raw, nil
}

func TestDestinationPostsRequests(t *testing.T) {
	for _, base := range []string{"", "https://destinations.invalid/prefix"} {
		for _, body := range []string{`{}`, `{"filters":{}}`, ` {"filters":{"member_id":9007199254740993,"service_type_id":["a",0,null]},"order_by":[["destination_name","desc"],["destination_name","asc"]],"page":0,"per_page":0,"group_by":"","timezone":"","fields":[],"route":{"filters":{"is_roundtrip":false,"member_ids":[0,9007199254740993]},"exclude_ids":[]}} `} {
			service, fixture := newDestinationPostFixture(base, "/list", body, `{"items":[]}`)
			input := json.RawMessage(body)
			client := service.Client.Client
			result, err := service.GetDestinationsList(input)
			if err != nil || result.Items == nil || len(result.Items) != 0 || string(input) != body || fixture.calls != 1 || !fixture.body.closed {
				t.Fatal("list request, empty items or ownership changed", err)
			}
			if service.Client.Client != client || client.Transport != fixture || (base != "" && client.Timeout != 13*time.Second) {
				t.Fatal("configured client changed")
			}
		}
		coordinates := []routing.DestinationSequenceCoordinate{{Latitude: 0, Longitude: 0}, {Latitude: 1.2345678901234567, Longitude: -0.000000000000123}, {Latitude: 0, Longitude: 0}}
		before := append([]routing.DestinationSequenceCoordinate(nil), coordinates...)
		payload := `{"coordinates":[{"lat":0,"lng":0},{"lat":1.2345678901234567,"lng":-1.23e-13},{"lat":0,"lng":0}]}`
		service, fixture := newDestinationPostFixture(base, "/sequence", payload, `{"optimized_sequence":[2,0,1]}`)
		result, err := service.GetDestinationSequence(coordinates)
		if err != nil || !reflect.DeepEqual(result.OptimizedSequence, []int64{2, 0, 1}) || !reflect.DeepEqual(coordinates, before) || fixture.calls != 1 || !fixture.body.closed {
			t.Fatal("coordinate precision, zeros, order or ownership changed", err)
		}
	}
}

func TestDestinationPostsResponses(t *testing.T) {
	for _, status := range []int{200, 201, 202} {
		body := ` {"items":[{"route_destination_id":9007199254740993,"is_visited":"0","future":null},{"route_destination_id":0,"is_visited":false}],"meta":{"total":9007199254740993},"links":{"next":"opaque"}} `
		service, fixture := newDestinationPostFixture("", "/list", `{"filters":{}}`, body)
		fixture.status = status
		result, err := service.GetDestinationsList(json.RawMessage(`{"filters":{}}`))
		if err != nil || len(result.Items) != 2 || string(result.Items[0]) != `{"route_destination_id":9007199254740993,"is_visited":"0","future":null}` || string(result.Raw) != body || fixture.calls != 1 {
			t.Fatal("list projection, precision, flags or metadata changed")
		}
		body = `{"optimized_sequence":[2,0,2,9007199254740993],"future":{"exact":9007199254740993}}`
		service, fixture = newDestinationPostFixture("", "/sequence", `{"coordinates":[{"lat":0,"lng":0}]}`, body)
		fixture.status = status
		sequence, err := service.GetDestinationSequence([]routing.DestinationSequenceCoordinate{{}})
		if err != nil || !reflect.DeepEqual(sequence.OptimizedSequence, []int64{2, 0, 2, 9007199254740993}) || string(sequence.Raw) != body {
			t.Fatal("sequence order, precision or raw metadata changed")
		}
	}
	for _, sequence := range []bool{false, true} {
		path, payload, field := "/list", `{"filters":{}}`, "items"
		if sequence {
			path, payload, field = "/sequence", `{"coordinates":[{"lat":0,"lng":0}]}`, "optimized_sequence"
		}
		for _, value := range []string{"[]", "null"} {
			body := `{"` + field + `":` + value + `}`
			service, _ := newDestinationPostFixture("", path, payload, body)
			raw, err := callDestinationPost(service, sequence)
			if err != nil || string(raw) != body {
				t.Fatal("empty/null result changed")
			}
		}
		invalid := []string{"", "null", "[]", `"text"`, `{`, `{} {}`, `{"` + field + `":{}}`}
		if sequence {
			invalid = append(invalid, `{"optimized_sequence":[null]}`, `{"optimized_sequence":[1.5]}`, `{"optimized_sequence":["1"]}`, `{"optimized_sequence":[9223372036854775808]}`)
		}
		for _, body := range invalid {
			service, fixture := newDestinationPostFixture("", path, payload, body)
			if raw, err := callDestinationPost(service, sequence); err == nil || raw != nil || !fixture.body.closed {
				t.Fatal("malformed destination response accepted")
			}
		}
	}
}

func TestDestinationPostsErrors(t *testing.T) {
	for _, sequence := range []bool{false, true} {
		for _, failure := range []string{"transport", "read", "http-read", "400", "307", "308"} {
			t.Run(fmt.Sprintf("sequence=%t/%s", sequence, failure), func(t *testing.T) {
				path, payload := "/list", `{"filters":{}}`
				if sequence {
					path, payload = "/sequence", `{"coordinates":[{"lat":0,"lng":0}]}`
				}
				service, fixture := newDestinationPostFixture("", path, payload, "partial")
				cause := errors.New("synthetic secret detail")
				switch failure {
				case "transport":
					fixture.err = cause
				case "400", "http-read":
					fixture.status = 400
				case "307":
					fixture.status = 307
				case "308":
					fixture.status = 308
				}
				if failure == "read" || failure == "http-read" {
					fixture.body.Reader = io.MultiReader(strings.NewReader("partial"), noteReadFailure{})
				}
				redirects := 0
				policy := errors.New("original policy")
				service.Client.Client.CheckRedirect = func(*http.Request, []*http.Request) error { redirects++; return policy }
				raw, err := callDestinationPost(service, sequence)
				if err == nil || raw != nil || fixture.calls != 1 || redirects != 0 || (failure != "transport" && !fixture.body.closed) || service.Client.Client.CheckRedirect(nil, nil) != policy || redirects != 1 || strings.Contains(err.Error(), "synthetic") || strings.Contains(err.Error(), "api_key") || strings.Contains(err.Error(), "partial") {
					t.Fatal("destination POST failure leaked data, replayed or changed closure/policy")
				}
				if failure == "transport" {
					if !errors.Is(err, cause) {
						t.Fatal("transport cause lost")
					}
					return
				}
				if failure == "read" || failure == "http-read" {
					if !errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, route4me.InvalidStatusCode) {
						t.Fatal("read error precedence changed")
					}
				} else if !errors.Is(err, route4me.InvalidStatusCode) {
					t.Fatal("HTTP error cause lost")
				}
			})
		}
	}
}

func TestDestinationPostsValidationAndOwnership(t *testing.T) {
	for _, body := range []json.RawMessage{nil, {}, json.RawMessage(`null`), json.RawMessage(`[]`), json.RawMessage(`"text"`), json.RawMessage(`{`)} {
		service, fixture := newDestinationPostFixture("", "/list", "", "{}")
		if result, err := service.GetDestinationsList(body); err == nil || result != nil || fixture.calls != 0 {
			t.Fatal("invalid list request reached transport")
		}
	}
	for _, coordinates := range [][]routing.DestinationSequenceCoordinate{nil, {}, {{Latitude: math.NaN()}}, {{Longitude: math.Inf(1)}}} {
		service, fixture := newDestinationPostFixture("", "/sequence", "", "{}")
		if result, err := service.GetDestinationSequence(coordinates); err == nil || result != nil || fixture.calls != 0 {
			t.Fatal("invalid sequence request reached transport")
		}
	}
	input := json.RawMessage(`{"filters":{"member_id":9007199254740993}}`)
	service, fixture := newDestinationPostFixture("", "/list", string(input), `{"items":[]}`)
	service.Client.Client.Transport = calendarTransport(func(request *http.Request) (*http.Response, error) {
		for i := range input {
			input[i] = ' '
		}
		return fixture.RoundTrip(request)
	})
	if _, err := service.GetDestinationsList(input); err != nil || fixture.calls != 1 {
		t.Fatal("request body aliases caller storage", err)
	}
}

func ExampleV5Service_GetDestinationsList() {
	service, _ := newDestinationPostFixture("", "/list", `{"filters":{"route_id":"route-a"},"fields":["destination_name"],"page":1,"per_page":2}`, `{"items":[{"destination_name":"Depot"},{"destination_name":"Stop"}]}`)
	result, err := service.GetDestinationsList(json.RawMessage(`{"filters":{"route_id":"route-a"},"fields":["destination_name"],"page":1,"per_page":2}`))
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(len(result.Items), string(result.Items[1]))
	// Output: 2 {"destination_name":"Stop"}
}

func ExampleV5Service_GetDestinationSequence() {
	service, _ := newDestinationPostFixture("", "/sequence", `{"coordinates":[{"lat":0,"lng":0},{"lat":1,"lng":1},{"lat":2,"lng":2}]}`, `{"optimized_sequence":[0,2,1]}`)
	result, err := service.GetDestinationSequence([]routing.DestinationSequenceCoordinate{{}, {Latitude: 1, Longitude: 1}, {Latitude: 2, Longitude: 2}})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(result.OptimizedSequence)
	// Output: [0 2 1]
}
