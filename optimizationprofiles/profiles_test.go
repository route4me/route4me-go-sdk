package optimizationprofiles_test

import (
	"context"
	"encoding/json"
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
	"github.com/route4me/route4me-go-sdk/optimizationprofiles"
)

const profilePath = "/api/v5.0/optimization-profiles"
const updateBody = ` {"profile_name":"Synthetic","is_default":false,"driver_id":9007199254740993,"max_volume":0.1234567890123456789,"vehicle_id":null} `
const saveBody = `{"items":[{"guid":"synthetic-guid","id":"synthetic-id","parts":[{"guid":"part-a","data":{"is_default":false,"driver_id":9007199254740993},"config":{}},{"guid":"part-b","data":{"precision":0.1234567890123456789,"nullable":null}}]}]}`
const deleteBody = `{"items":[{"id":"second"},{"id":"first"},{"id":"second"}]}`

type fixtureBody struct {
	io.Reader
	closed int
}

func (body *fixtureBody) Close() error { body.closed++; return nil }

type fixture struct {
	method, host, path, payload string
	status                      int
	calls                       int
	body                        *fixtureBody
	err                         error
	beforeRead                  func()
}

// All traffic terminates in this fixture, including unexpected requests.
func (f *fixture) RoundTrip(request *http.Request) (*http.Response, error) {
	f.calls++
	if f.calls != 1 || request.Method != f.method || request.URL.Scheme != "https" || request.URL.Host != f.host || request.URL.EscapedPath() != f.path || request.URL.Fragment != "" ||
		!reflect.DeepEqual(request.URL.Query(), url.Values{"api_key": {"synthetic +&?key"}}) || request.Header.Get("Accept") != "application/json" || request.Header.Get("Authorization") != "" || request.GetBody != nil {
		return nil, errors.New("unexpected optimization-profile request")
	}
	if f.beforeRead != nil {
		f.beforeRead()
	}
	if f.payload == "" {
		if request.Body != nil || request.ContentLength != 0 || request.Header.Get("Content-Type") != "" {
			return nil, errors.New("unexpected read/delete body")
		}
	} else {
		if request.Body == nil {
			return nil, errors.New("missing profile body")
		}
		defer request.Body.Close()
		body, err := io.ReadAll(request.Body)
		if err != nil || string(body) != f.payload || request.ContentLength != int64(len(body)) || request.Header.Get("Content-Type") != "application/json" {
			return nil, errors.New("profile body changed")
		}
	}
	if f.err != nil {
		return nil, f.err
	}
	return &http.Response{StatusCode: f.status, Body: f.body, Request: request, Header: http.Header{"Location": {"https://elsewhere.invalid/do-not-follow"}}}, nil
}

func newFixture(baseURL, method, path, payload, response string) (*optimizationprofiles.Service, *fixture) {
	var service *optimizationprofiles.Service
	if baseURL == "" {
		service = optimizationprofiles.NewService("synthetic +&?key")
		baseURL = optimizationprofiles.BaseURL
	} else {
		service = optimizationprofiles.NewServiceWithOptions("synthetic +&?key", 9*time.Second, baseURL)
	}
	parsed, err := url.Parse(baseURL)
	if err != nil {
		panic(err)
	}
	f := &fixture{method: method, host: parsed.Host, path: parsed.EscapedPath() + path, payload: payload, status: 200, body: &fixtureBody{Reader: strings.NewReader(response)}}
	service.Client.Client.Transport = f
	return service, f
}

var operations = []struct {
	name, method, suffix, payload string
	byID                          bool
	call                          func(*optimizationprofiles.Service, string, json.RawMessage) error
}{
	{"create", "POST", "", updateBody, false, func(s *optimizationprofiles.Service, _ string, body json.RawMessage) error {
		_, err := s.Create(body)
		return err
	}},
	{"list", "GET", "/data-list", "", false, func(s *optimizationprofiles.Service, _ string, _ json.RawMessage) error {
		_, err := s.List()
		return err
	}},
	{"get", "GET", "", "", true, func(s *optimizationprofiles.Service, id string, _ json.RawMessage) error {
		_, err := s.Get(id)
		return err
	}},
	{"update", "PUT", "", updateBody, true, func(s *optimizationprofiles.Service, id string, body json.RawMessage) error {
		_, err := s.Update(id, body)
		return err
	}},
	{"delete", "DELETE", "", "", true, func(s *optimizationprofiles.Service, id string, _ json.RawMessage) error {
		_, err := s.Delete(id)
		return err
	}},
	{"save entities", "POST", "/save-entities", saveBody, false, func(s *optimizationprofiles.Service, _ string, body json.RawMessage) error {
		_, err := s.SaveEntities(body)
		return err
	}},
	{"delete entities", "POST", "/delete-entities", deleteBody, false, func(s *optimizationprofiles.Service, _ string, body json.RawMessage) error {
		_, err := s.DeleteEntities(body)
		return err
	}},
}

func TestOptimizationProfilesRequests(t *testing.T) {
	for _, operation := range operations {
		for _, baseURL := range []string{"", "https://example.invalid/prefix"} {
			for _, id := range []string{"synthetic-id", "0009007199254740993", "a/b ?#%+雪"} {
				path := profilePath + operation.suffix
				if operation.byID {
					path += "/" + url.PathEscape(id)
				}
				service, f := newFixture(baseURL, operation.method, path, operation.payload, `{}`)
				client := service.Client.Client
				redirects := 0
				client.CheckRedirect = func(*http.Request, []*http.Request) error { redirects++; return nil }
				policy := reflect.ValueOf(client.CheckRedirect).Pointer()
				input := json.RawMessage(operation.payload)
				if err := operation.call(service, id, input); err != nil || f.calls != 1 || f.body.closed != 1 || string(input) != operation.payload {
					t.Fatalf("%s wire contract failed: %v", operation.name, err)
				}
				wantTimeout := 9 * time.Second
				if baseURL == "" {
					wantTimeout = route4me.DefaultTimeout
				}
				if service.Client.Client != client || client.Transport != f || client.Timeout != wantTimeout || reflect.ValueOf(client.CheckRedirect).Pointer() != policy || redirects != 0 {
					t.Fatal("configured client changed")
				}
			}
		}
		if operation.payload != "" {
			path := profilePath + operation.suffix
			if operation.byID {
				path += "/synthetic"
			}
			service, f := newFixture("", operation.method, path, operation.payload, `{}`)
			input := json.RawMessage(operation.payload)
			f.beforeRead = func() {
				for i := range input {
					input[i] = 'X'
				}
			}
			if err := operation.call(service, "synthetic", input); err != nil {
				t.Fatal("request body shares caller storage")
			}
		}
	}
}

func TestOptimizationProfilesResponses(t *testing.T) {
	const profile = `{"optimization_profile_id":"profile-a","driver_id":9007199254740993,"max_volume":0.1234567890123456789,"is_default":false,"vehicle_id":null,"future":{}}`
	for _, status := range []int{200, 201, 202} {
		for _, operation := range operations {
			path := profilePath + operation.suffix
			if operation.byID {
				path += "/synthetic"
			}
			body := `{"items":[` + profile + `,{"id":"second"}],"meta":{"total":9007199254740995}}`
			if operation.name == "get" || operation.name == "update" || operation.name == "create" {
				body = `{"data":` + profile + `,"future":{"version":9007199254740995}}`
			} else if operation.name == "delete" {
				body = `{"status":false,"future":9007199254740995}`
			}
			service, f := newFixture("", operation.method, path, operation.payload, body)
			f.status = status
			var row optimizationprofiles.Object
			var raw json.RawMessage
			var err error
			switch operation.name {
			case "get", "update", "create":
				var result *optimizationprofiles.ProfileResponse
				switch operation.name {
				case "get":
					result, err = service.Get("synthetic")
				case "update":
					result, err = service.Update("synthetic", json.RawMessage(updateBody))
				case "create":
					result, err = service.Create(json.RawMessage(updateBody))
				}
				if result != nil {
					row, raw = result.Data, result.Raw
				}
			case "delete":
				var result *optimizationprofiles.Deletion
				result, err = service.Delete("synthetic")
				if result == nil || result.Status == nil || *result.Status {
					t.Fatal("false deletion acknowledgment changed")
				}
				raw = result.Raw
			default:
				var result *optimizationprofiles.Collection
				switch operation.name {
				case "list":
					result, err = service.List()
				case "save entities":
					result, err = service.SaveEntities(json.RawMessage(saveBody))
				case "delete entities":
					result, err = service.DeleteEntities(json.RawMessage(deleteBody))
				}
				if result == nil || len(result.Items) != 2 || string(result.Items[1]["id"]) != `"second"` {
					t.Fatal("collection order changed")
				}
				row, raw = result.Items[0], result.Raw
			}
			if err != nil || string(raw) != body || f.body.closed != 1 || f.calls != 1 {
				t.Fatalf("response changed: %v", err)
			}
			if operation.name != "delete" && (string(row["driver_id"]) != "9007199254740993" || string(row["max_volume"]) != "0.1234567890123456789" || string(row["vehicle_id"]) != "null" || string(row["is_default"]) != "false") {
				t.Fatal("JSON value types or precision changed")
			}
		}
	}
	for _, body := range []string{`{}`, `{"items":null}`, `{"items":[]}`} {
		service, _ := newFixture("", "GET", profilePath+"/data-list", "", body)
		result, err := service.List()
		if err != nil || result == nil || len(result.Items) != 0 || (result.Items == nil) == strings.Contains(body, "[]") {
			t.Fatal("empty/missing/null items changed")
		}
	}
	service, _ := newFixture("", "POST", profilePath+"/save-entities", saveBody, saveBody)
	entities, err := service.SaveEntities(json.RawMessage(saveBody))
	if err != nil || entities == nil || len(entities.Items) != 1 || string(entities.Raw) != saveBody || string(entities.Items[0]["parts"]) != `[{"guid":"part-a","data":{"is_default":false,"driver_id":9007199254740993},"config":{}},{"guid":"part-b","data":{"precision":0.1234567890123456789,"nullable":null}}]` {
		t.Fatal("nested entity response fields changed")
	}
	for _, body := range []string{`{}`, `{"data":null}`, `{"data":{}}`} {
		service, _ := newFixture("", "GET", profilePath+"/synthetic", "", body)
		result, err := service.Get("synthetic")
		if err != nil || result == nil || (result.Data == nil) == strings.Contains(body, `"data":{}`) {
			t.Fatal("empty/missing/null data changed")
		}
	}
	for _, body := range []string{`{}`, `{"status":null}`, `{"status":true}`} {
		service, _ := newFixture("", "DELETE", profilePath+"/synthetic", "", body)
		result, err := service.Delete("synthetic")
		if err != nil || result == nil || (result.Status == nil) == strings.Contains(body, "true") {
			t.Fatal("nullable status changed")
		}
	}
	for _, operation := range operations {
		path, body := profilePath+operation.suffix, `{"items":[17]}`
		if operation.byID {
			path += "/synthetic"
		}
		if operation.name == "get" || operation.name == "update" || operation.name == "create" {
			body = `{"data":[]}`
		}
		if operation.name == "delete" {
			body = `{"status":"true"}`
		}
		service, f := newFixture("", operation.method, path, operation.payload, body)
		if err := operation.call(service, "synthetic", json.RawMessage(operation.payload)); err == nil || f.body.closed != 1 {
			t.Fatal("invalid envelope field type was coerced")
		}
	}
}

type readFailure struct{}

func (readFailure) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestOptimizationProfilesErrors(t *testing.T) {
	for _, operation := range operations {
		path := profilePath + operation.suffix
		if operation.byID {
			path += "/synthetic"
		}
		for _, status := range []int{302, 307, 308, 400, 404, 500} {
			service, f := newFixture("", operation.method, path, operation.payload, "synthetic error")
			f.status = status
			redirects := 0
			service.Client.Client.CheckRedirect = func(*http.Request, []*http.Request) error { redirects++; return nil }
			err := operation.call(service, "synthetic", json.RawMessage(operation.payload))
			var httpErr *optimizationprofiles.HTTPError
			if !errors.Is(err, route4me.InvalidStatusCode) || !errors.As(err, &httpErr) || httpErr.StatusCode != status || string(httpErr.Body) != "synthetic error" || f.calls != 1 || f.body.closed != 1 || redirects != 0 || strings.Contains(err.Error(), "synthetic") {
				t.Fatal("HTTP error or redirect refusal changed")
			}
		}
		for _, body := range []string{"", "null", "[]", "17", "{", "{} {}"} {
			service, f := newFixture("", operation.method, path, operation.payload, body)
			if err := operation.call(service, "synthetic", json.RawMessage(operation.payload)); err == nil || f.body.closed != 1 {
				t.Fatal("invalid envelope accepted or left open")
			}
		}
		for _, status := range []int{200, 500} {
			service, f := newFixture("", operation.method, path, operation.payload, "partial")
			f.status = status
			f.body.Reader = io.MultiReader(f.body.Reader, readFailure{})
			err := operation.call(service, "synthetic", json.RawMessage(operation.payload))
			if !errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, route4me.InvalidStatusCode) || f.calls != 1 || f.body.closed != 1 {
				t.Fatal("read-error precedence changed")
			}
		}
		service, f := newFixture("", operation.method, path, operation.payload, "")
		f.err = context.DeadlineExceeded
		err := operation.call(service, "synthetic", json.RawMessage(operation.payload))
		var timeout interface{ Timeout() bool }
		if !errors.Is(err, context.DeadlineExceeded) || !errors.As(err, &timeout) || !timeout.Timeout() || f.calls != 1 || strings.Contains(err.Error(), "api_key") || strings.Contains(err.Error(), "synthetic") {
			t.Fatal("safe error or transport cause changed")
		}
	}
}

func TestOptimizationProfilesValidation(t *testing.T) {
	service, f := newFixture("", "GET", "", "", "")
	for _, body := range []string{"", "null", "[]", "{}", `{"PROFILE_NAME":"wrong key"}`, `{"profile_name":true}`, `{"profile_name":" \t "}`, `{"profile_name":"ok"} {}`} {
		if result, err := service.Create(json.RawMessage(body)); result != nil || err == nil {
			t.Fatal("invalid create fields accepted")
		}
	}
	for _, id := range []string{"", " \t\n", ".", ".."} {
		for _, operation := range operations {
			if operation.byID && operation.call(service, id, json.RawMessage(operation.payload)) == nil {
				t.Fatal("invalid profile ID accepted")
			}
		}
	}
	for _, body := range []json.RawMessage{nil, json.RawMessage("null"), json.RawMessage("[]"), json.RawMessage("{} {}"), json.RawMessage("\u00a0{}\u00a0")} {
		if _, err := service.Update("synthetic", body); err == nil {
			t.Fatal("invalid update object accepted")
		}
		if _, err := service.SaveEntities(body); err == nil {
			t.Fatal("invalid save object accepted")
		}
		if _, err := service.DeleteEntities(body); err == nil {
			t.Fatal("invalid delete object accepted")
		}
	}
	for _, body := range []string{`{}`, `{"items":null}`, `{"items":[]}`, `{"items":{}}`, `{"items":"invalid"}`} {
		if _, err := service.SaveEntities(json.RawMessage(body)); err == nil {
			t.Fatal("invalid entity items accepted")
		}
		if _, err := service.DeleteEntities(json.RawMessage(body)); err == nil {
			t.Fatal("invalid delete items accepted")
		}
	}
	service.Client.BaseURL = ":invalid-private"
	if _, err := service.List(); err == nil || strings.Contains(err.Error(), "private") {
		t.Fatal("invalid URL accepted or rendered")
	}
	if f.calls != 0 {
		t.Fatal("invalid input reached transport")
	}
	service, _ = newFixture("", "PUT", profilePath+"/synthetic", `{}`, `{"data":{}}`)
	if _, err := service.Update("synthetic", json.RawMessage(`{}`)); err != nil {
		t.Fatal("empty update object changed")
	}
}

func ExampleService_List() {
	service, _ := newFixture("", "GET", profilePath+"/data-list", "", `{"items":[{"optimization_profile_id":"synthetic-profile"}]}`)
	result, err := service.List()
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("Profiles:", len(result.Items))
	// Output: Profiles: 1
}

func ExampleService_Get() {
	service, _ := newFixture("", "GET", profilePath+"/synthetic", "", `{"data":{"profile_name":"Synthetic"}}`)
	result, err := service.Get("synthetic")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("Name:", string(result.Data["profile_name"]))
	// Output: Name: "Synthetic"
}

func ExampleService_Update() {
	service, _ := newFixture("", "PUT", profilePath+"/synthetic", `{"profile_name":"Updated","is_default":false}`, `{"data":{"profile_name":"Updated"}}`)
	result, err := service.Update("synthetic", json.RawMessage(`{"profile_name":"Updated","is_default":false}`))
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("Name:", string(result.Data["profile_name"]))
	// Output: Name: "Updated"
}

func ExampleService_Create() {
	const request = `{"profile_name":"City","is_default":false}`
	const response = `{"data":{"optimization_profile_id":"new","profile_name":"City"},"unknown":9007199254740993}`
	service, _ := newFixture("", "POST", profilePath, request, response)
	result, err := service.Create(json.RawMessage(request))
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(string(result.Data["optimization_profile_id"]))
	// Output: "new"
}

func ExampleService_Delete() {
	service, _ := newFixture("", "DELETE", profilePath+"/synthetic", "", `{"status":true}`)
	result, err := service.Delete("synthetic")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("Acknowledged:", result.Status != nil && *result.Status)
	// Output: Acknowledged: true
}

func ExampleService_SaveEntities() {
	service, _ := newFixture("", "POST", profilePath+"/save-entities", saveBody, `{"items":[{"id":"synthetic-id"}]}`)
	result, err := service.SaveEntities(json.RawMessage(saveBody))
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("Returned entities:", len(result.Items))
	// Output: Returned entities: 1
}

func ExampleService_DeleteEntities() {
	service, _ := newFixture("", "POST", profilePath+"/delete-entities", deleteBody, `{"items":[]}`)
	result, err := service.DeleteEntities(json.RawMessage(deleteBody))
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("Returned entities:", len(result.Items))
	// Output: Returned entities: 0
}
