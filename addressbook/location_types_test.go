package addressbook_test

import (
	"context"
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
	"github.com/route4me/route4me-go-sdk/addressbook"
)

const locationTypeTestPath = "/api/v5.0/address-book/locations/types"

type locationTypeBody struct {
	io.Reader
	closed int
}

func (body *locationTypeBody) Close() error { body.closed++; return nil }

type locationTypeFixture struct {
	method, host, path, payload string
	status                      int
	calls                       int
	body                        *locationTypeBody
	err                         error
}

// Every request terminates in this fixture, including unexpected requests.
func (fixture *locationTypeFixture) RoundTrip(request *http.Request) (*http.Response, error) {
	fixture.calls++
	if fixture.calls != 1 || request.Method != fixture.method || request.URL.Scheme != "https" || request.URL.Host != fixture.host ||
		request.URL.EscapedPath() != fixture.path || request.URL.Fragment != "" ||
		!reflect.DeepEqual(request.URL.Query(), url.Values{"api_key": {"synthetic +&?key"}}) ||
		request.Header.Get("Accept") != "application/json" || request.Header.Get("Authorization") != "" {
		return nil, errors.New("unexpected location-type request")
	}
	if fixture.payload == "" {
		if request.Body != nil || request.ContentLength != 0 || request.Header.Get("Content-Type") != "" {
			return nil, errors.New("unexpected location-type body")
		}
	} else {
		defer request.Body.Close()
		body, err := io.ReadAll(request.Body)
		if err != nil || string(body) != fixture.payload || request.ContentLength != int64(len(body)) || request.Header.Get("Content-Type") != "application/json" {
			return nil, errors.New("location-type JSON changed")
		}
	}
	if fixture.err != nil {
		return nil, fixture.err
	}
	return &http.Response{
		StatusCode: fixture.status, Body: fixture.body, Request: request,
		Header: http.Header{"Location": {"https://elsewhere.invalid/do-not-follow"}},
	}, nil
}

func newLocationTypeFixture(baseURL, method, path, payload, body string) (*addressbook.V5Service, *locationTypeFixture) {
	var service *addressbook.V5Service
	if baseURL == "" {
		service = addressbook.NewV5Service("synthetic +&?key")
		baseURL = addressbook.V5BaseURL
	} else {
		service = addressbook.NewV5ServiceWithOptions("synthetic +&?key", 11*time.Second, baseURL)
	}
	parsed, err := url.Parse(baseURL)
	if err != nil {
		panic(err)
	}
	fixture := &locationTypeFixture{
		method: method, host: parsed.Host, path: parsed.EscapedPath() + path, payload: payload,
		status: 200, body: &locationTypeBody{Reader: strings.NewReader(body)},
	}
	service.Client.Client.Transport = fixture
	return service, fixture
}

var locationTypeOperations = []struct {
	name, method, suffix, payload string
	call                          func(*addressbook.V5Service, string) error
}{
	{"list", "GET", "", "", func(s *addressbook.V5Service, _ string) error { _, err := s.GetLocationTypes(); return err }},
	{"get", "GET", "/", "", func(s *addressbook.V5Service, id string) error { _, err := s.GetLocationType(id); return err }},
	{"update", "PUT", "/", `{"name":"Synthetic","is_parent_type":false,"is_child_type":false}`, func(s *addressbook.V5Service, id string) error {
		_, err := s.UpdateLocationType(id, &addressbook.LocationTypeUpdate{Name: "Synthetic"})
		return err
	}},
	{"delete", "DELETE", "/", "", func(s *addressbook.V5Service, id string) error { _, err := s.DeleteLocationType(id); return err }},
}

func TestLocationTypesRequests(t *testing.T) {
	for _, operation := range locationTypeOperations {
		for _, baseURL := range []string{"", "https://example.invalid/prefix"} {
			for _, id := range []string{"synthetic-type", "9007199254740993", "a/b ?#%+雪"} {
				path := locationTypeTestPath
				if operation.suffix != "" {
					path += operation.suffix + url.PathEscape(id)
				}
				service, fixture := newLocationTypeFixture(baseURL, operation.method, path, operation.payload, `{}`)
				client := service.Client.Client
				redirects := 0
				client.CheckRedirect = func(*http.Request, []*http.Request) error { redirects++; return nil }
				policy := reflect.ValueOf(client.CheckRedirect).Pointer()
				if err := operation.call(service, id); err != nil || fixture.calls != 1 || fixture.body.closed != 1 {
					t.Fatalf("%s failed: %v", operation.name, err)
				}
				wantTimeout := 11 * time.Second
				if baseURL == "" {
					wantTimeout = route4me.DefaultTimeout
				}
				if service.Client.Client != client || client.Transport != fixture || client.Timeout != wantTimeout || reflect.ValueOf(client.CheckRedirect).Pointer() != policy || redirects != 0 {
					t.Fatal("configured client changed")
				}
			}
		}
	}
	for _, description := range []*string{nil, func() *string { text := ""; return &text }(), func() *string { text := "Synthetic description"; return &text }()} {
		input := &addressbook.LocationTypeUpdate{Name: " Synthetic <name> ", Description: description, IsParentType: true, IsChildType: false}
		before := *input
		payload := `{"name":" Synthetic \u003cname\u003e "`
		if description != nil {
			payload += `,"description":"` + *description + `"`
		}
		payload += `,"is_parent_type":true,"is_child_type":false}`
		service, fixture := newLocationTypeFixture("", "PUT", locationTypeTestPath+"/synthetic", payload, `{"location_type_id":"synthetic"}`)
		result, err := service.UpdateLocationType("synthetic", input)
		if err != nil || string(result["location_type_id"]) != `"synthetic"` || *input != before || fixture.calls != 1 {
			t.Fatal("update fields or input ownership changed")
		}
	}
}

func TestLocationTypesResponses(t *testing.T) {
	const resource = `{"location_type_id":"synthetic","name":"Synthetic","description":null,"is_parent_type":false,"is_child_type":null,"root_member_id":9007199254740993,"future":{"precise":0.1234567890123456789}}`
	for _, status := range []int{200, 201, 202} {
		for _, operation := range locationTypeOperations[:3] {
			path, body := locationTypeTestPath, resource
			if operation.suffix != "" {
				path += "/synthetic"
			} else {
				body = `{"data":[` + resource + `,{"location_type_id":"second"}],"meta":{"total":9007199254740995},"links":{"next":"https://elsewhere.invalid/page"},"future":true}`
			}
			service, fixture := newLocationTypeFixture("", operation.method, path, operation.payload, body)
			fixture.status = status
			var row addressbook.LocationTypeFields
			var err error
			if operation.name == "list" {
				var page *addressbook.LocationTypePage
				page, err = service.GetLocationTypes()
				if err != nil || page == nil || len(page.Data) != 2 || string(page.Data[1]["location_type_id"]) != `"second"` || string(page.Raw) != body || string(page.Meta) != `{"total":9007199254740995}` || string(page.Links) != `{"next":"https://elsewhere.invalid/page"}` {
					t.Fatalf("collection shape changed: %v", err)
				}
				row = page.Data[0]
			} else if operation.name == "get" {
				row, err = service.GetLocationType("synthetic")
			} else {
				row, err = service.UpdateLocationType("synthetic", &addressbook.LocationTypeUpdate{Name: "Synthetic"})
			}
			if err != nil || string(row["root_member_id"]) != "9007199254740993" || string(row["description"]) != "null" || string(row["is_parent_type"]) != "false" || string(row["future"]) != `{"precise":0.1234567890123456789}` || fixture.calls != 1 || fixture.body.closed != 1 {
				t.Fatal("resource field types, precision or closure changed")
			}
		}
	}
	for _, data := range []string{`[]`, `null`} {
		service, _ := newLocationTypeFixture("", "GET", locationTypeTestPath, "", `{"data":`+data+`}`)
		page, err := service.GetLocationTypes()
		if err != nil || page == nil || len(page.Data) != 0 || (page.Data == nil) != (data == "null") {
			t.Fatal("empty and null collections conflated")
		}
	}
	for _, body := range []string{`{"status":true,"future":7}`, `{"status":false}`, `{"status":null}`, `{}`} {
		service, _ := newLocationTypeFixture("", "DELETE", locationTypeTestPath+"/synthetic", "", body)
		result, err := service.DeleteLocationType("synthetic")
		if err != nil || result == nil || string(result.Raw) != body {
			t.Fatal("deletion acknowledgment changed")
		}
		if strings.Contains(body, "true") || strings.Contains(body, "false") {
			if result.Status == nil || *result.Status != strings.Contains(body, "true") {
				t.Fatal("deletion status changed")
			}
		} else if result.Status != nil {
			t.Fatal("missing/null deletion status became false")
		}
	}
}

type locationTypeReadFailure struct{}

func (locationTypeReadFailure) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestLocationTypesErrorsAndRedirects(t *testing.T) {
	for _, operation := range locationTypeOperations {
		path := locationTypeTestPath
		if operation.suffix != "" {
			path += "/synthetic"
		}
		for _, status := range []int{302, 307, 308, 400, 500} {
			service, fixture := newLocationTypeFixture("", operation.method, path, operation.payload, "synthetic error body")
			fixture.status = status
			redirects := 0
			service.Client.Client.CheckRedirect = func(*http.Request, []*http.Request) error { redirects++; return nil }
			err := operation.call(service, "synthetic")
			var httpErr *addressbook.HTTPError
			if !errors.Is(err, route4me.InvalidStatusCode) || !errors.As(err, &httpErr) || httpErr.StatusCode != status || string(httpErr.Body) != "synthetic error body" || fixture.calls != 1 || fixture.body.closed != 1 || redirects != 0 || strings.Contains(err.Error(), "synthetic") {
				t.Fatal("HTTP error, closure or redirect refusal changed")
			}
		}
		for _, body := range []string{"", "null", "[]", "17", "{", "{} {}"} {
			service, fixture := newLocationTypeFixture("", operation.method, path, operation.payload, body)
			if err := operation.call(service, "synthetic"); err == nil || fixture.body.closed != 1 {
				t.Fatal("invalid response object accepted or left open")
			}
		}
		for _, status := range []int{200, 500} {
			service, fixture := newLocationTypeFixture("", operation.method, path, operation.payload, "partial")
			fixture.status = status
			fixture.body.Reader = io.MultiReader(fixture.body.Reader, locationTypeReadFailure{})
			err := operation.call(service, "synthetic")
			if !errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, route4me.InvalidStatusCode) || fixture.body.closed != 1 || fixture.calls != 1 {
				t.Fatal("read error precedence or closure changed")
			}
		}
		service, fixture := newLocationTypeFixture("", operation.method, path, operation.payload, "")
		fixture.err = context.DeadlineExceeded
		err := operation.call(service, "synthetic")
		var timeout interface{ Timeout() bool }
		if !errors.Is(err, context.DeadlineExceeded) || !errors.As(err, &timeout) || !timeout.Timeout() || fixture.calls != 1 || strings.Contains(err.Error(), "api_key") || strings.Contains(err.Error(), "synthetic") {
			t.Fatal("transport cause, timeout or safe error changed")
		}
	}
	for _, body := range []string{`{"status":1}`, `{"status":"true"}`} {
		service, _ := newLocationTypeFixture("", "DELETE", locationTypeTestPath+"/synthetic", "", body)
		if result, err := service.DeleteLocationType("synthetic"); result != nil || err == nil {
			t.Fatal("deletion status type was coerced")
		}
	}
}

func TestLocationTypesValidation(t *testing.T) {
	service, fixture := newLocationTypeFixture("", "GET", "", "", "")
	for _, operation := range locationTypeOperations[1:] {
		for _, id := range []string{"", " \t\n", ".", ".."} {
			if operation.call(service, id) == nil {
				t.Fatal("invalid ID accepted")
			}
		}
	}
	for _, input := range []*addressbook.LocationTypeUpdate{nil, {}, {Name: " \t\n"}} {
		if result, err := service.UpdateLocationType("synthetic", input); result != nil || err == nil {
			t.Fatal("invalid update name accepted")
		}
	}
	service.Client.BaseURL = ":invalid-private"
	if _, err := service.GetLocationTypes(); err == nil || strings.Contains(err.Error(), "private") {
		t.Fatal("invalid URL accepted or rendered")
	}
	if fixture.calls != 0 {
		t.Fatal("invalid input reached transport")
	}
}

func ExampleV5Service_GetLocationTypes() {
	service, _ := newLocationTypeFixture("", "GET", locationTypeTestPath, "", `{"data":[{"location_type_id":"synthetic-type"}],"meta":{"total":1}}`)
	page, err := service.GetLocationTypes()
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("Types:", len(page.Data))
	// Output: Types: 1
}

func ExampleV5Service_GetLocationType() {
	service, _ := newLocationTypeFixture("", "GET", locationTypeTestPath+"/synthetic-type", "", `{"location_type_id":"synthetic-type","name":"Synthetic"}`)
	result, err := service.GetLocationType("synthetic-type")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("Name:", string(result["name"]))
	// Output: Name: "Synthetic"
}

func ExampleV5Service_UpdateLocationType() {
	service, _ := newLocationTypeFixture("", "PUT", locationTypeTestPath+"/synthetic-type", `{"name":"Synthetic","is_parent_type":false,"is_child_type":true}`, `{"location_type_id":"synthetic-type","is_child_type":true}`)
	result, err := service.UpdateLocationType("synthetic-type", &addressbook.LocationTypeUpdate{Name: "Synthetic", IsChildType: true})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("Child type:", string(result["is_child_type"]))
	// Output: Child type: true
}

func ExampleV5Service_DeleteLocationType() {
	service, _ := newLocationTypeFixture("", "DELETE", locationTypeTestPath+"/synthetic-type", "", `{"status":true}`)
	result, err := service.DeleteLocationType("synthetic-type")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("Acknowledged:", result.Status != nil && *result.Status)
	// Output: Acknowledged: true
}
