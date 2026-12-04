package podworkflows_test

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
	"github.com/route4me/route4me-go-sdk/podworkflows"
)

const workflowPath = "/modules/api/v5.0/workflows"
const workflowBody = ` {"workflow_id":"synthetic","root_member_id":9007199254740993,"is_enabled":false,"is_default":false,"title":"","done_actions":[{"type":"singleChoice","required":false,"options":[{"value":0},{"value":null}]}],"failed_actions":[],"future":{"precise":0.1234567890123456789}} `

type trackedBody struct {
	io.Reader
	closed int
}

func (body *trackedBody) Close() error {
	body.closed++
	return nil
}

type fixture struct {
	method, host, path, payload string
	query                       url.Values
	status                      int
	body                        *trackedBody
	calls                       int
	err                         error
	beforeRead                  func()
}

func (f *fixture) RoundTrip(request *http.Request) (*http.Response, error) {
	f.calls++
	if request.Body != nil {
		defer request.Body.Close()
	}
	if f.calls != 1 || request.Method != f.method || request.URL.Scheme != "https" ||
		request.URL.Host != f.host || request.URL.EscapedPath() != f.path ||
		!reflect.DeepEqual(request.URL.Query(), f.query) || request.GetBody != nil ||
		request.Header.Get("Accept") != "application/json" {
		return nil, errors.New("unexpected synthetic workflow request")
	}
	if f.beforeRead != nil {
		f.beforeRead()
	}
	var payload []byte
	if request.Body != nil {
		var err error
		payload, err = io.ReadAll(request.Body)
		if err != nil {
			return nil, err
		}
	}
	if string(payload) != f.payload || request.ContentLength != int64(len(f.payload)) {
		return nil, errors.New("unexpected synthetic workflow body")
	}
	wantContentType := ""
	if f.payload != "" {
		wantContentType = "application/json"
	} else if request.Body != nil {
		return nil, errors.New("unexpected body on workflow read or delete")
	}
	if request.Header.Get("Content-Type") != wantContentType {
		return nil, errors.New("unexpected workflow content type")
	}
	if f.err != nil {
		return nil, f.err
	}
	return &http.Response{
		StatusCode: f.status,
		Header: http.Header{
			"Content-Type": []string{"application/json"},
			"Location":     []string{"https://example.invalid/never-follow"},
		},
		Body: f.body, Request: request,
	}, nil
}

func newFixture(base, method, path, payload, response string) (*podworkflows.Service, *fixture) {
	service := podworkflows.NewService("synthetic & key")
	host := "wh.route4me.com"
	if base != "" {
		service = podworkflows.NewServiceWithOptions("synthetic & key", 17*time.Second, base)
		host = "example.invalid"
	}
	f := &fixture{
		method: method, host: host, path: path, payload: payload,
		query:  url.Values{"api_key": []string{"synthetic & key"}},
		status: http.StatusOK, body: &trackedBody{Reader: strings.NewReader(response)},
	}
	service.Client.Client.Transport = f
	return service, f
}

var operations = []struct {
	name, method string
	byID         bool
	write        bool
	call         func(*podworkflows.Service, string, json.RawMessage) (json.RawMessage, error)
}{
	{"list", "GET", false, false, func(s *podworkflows.Service, _ string, _ json.RawMessage) (json.RawMessage, error) {
		result, err := s.List(nil)
		if err != nil {
			return nil, err
		}
		return result.Raw, nil
	}},
	{"get", "GET", true, false, func(s *podworkflows.Service, id string, _ json.RawMessage) (json.RawMessage, error) {
		result, err := s.Get(id)
		if err != nil {
			return nil, err
		}
		return result.Raw, nil
	}},
	{"create", "POST", false, true, func(s *podworkflows.Service, _ string, body json.RawMessage) (json.RawMessage, error) {
		result, err := s.Create(body)
		if err != nil {
			return nil, err
		}
		return result.Raw, nil
	}},
	{"update", "PUT", true, true, func(s *podworkflows.Service, id string, body json.RawMessage) (json.RawMessage, error) {
		result, err := s.Update(id, body)
		if err != nil {
			return nil, err
		}
		return result.Raw, nil
	}},
	{"delete", "DELETE", true, false, func(s *podworkflows.Service, id string, _ json.RawMessage) (json.RawMessage, error) {
		result, err := s.Delete(id)
		if err != nil {
			return nil, err
		}
		return result.Raw, nil
	}},
}

func TestPODWorkflowsRequests(t *testing.T) {
	for _, operation := range operations {
		for _, base := range []string{"", "https://example.invalid/custom"} {
			for _, id := range []string{"synthetic", " /?#% +雪", "000123"} {
				path, payload := workflowPath, ""
				if base != "" {
					path = "/custom/api/v5.0/workflows"
				}
				if operation.byID {
					path += "/" + url.PathEscape(id)
				}
				if operation.write {
					payload = workflowBody
				}
				service, f := newFixture(base, operation.method, path, payload, `{}`)
				client := service.Client.Client
				timeout := client.Timeout
				redirects := 0
				client.CheckRedirect = func(*http.Request, []*http.Request) error { redirects++; return nil }
				input := json.RawMessage(payload)
				_, err := operation.call(service, id, input)
				if err != nil || f.calls != 1 || f.body.closed != 1 || string(input) != payload {
					t.Fatalf("%s request changed: %v", operation.name, err)
				}
				if service.Client.Client != client || client.Transport != f || client.Timeout != timeout || redirects != 0 {
					t.Fatal("configured HTTP client changed")
				}
				_ = client.CheckRedirect(nil, nil)
				if redirects != 1 {
					t.Fatal("caller redirect policy changed")
				}
			}
		}
		if operation.write {
			path := workflowPath
			if operation.byID {
				path += "/synthetic"
			}
			service, f := newFixture("", operation.method, path, workflowBody, `{}`)
			input := json.RawMessage(workflowBody)
			f.beforeRead = func() {
				for i := range input {
					input[i] = 'X'
				}
			}
			if _, err := operation.call(service, "synthetic", input); err != nil {
				t.Fatal("request retained caller-owned payload storage")
			}
		}
	}
}

func TestPODWorkflowsListOptions(t *testing.T) {
	zero, cursor, search := int64(0), "cursor & /?", "snow 雪 & +"
	options := &podworkflows.ListOptions{PerPage: &zero, Cursor: &cursor, SearchQuery: &search,
		OrderBy: [][2]string{{"title", "asc"}, {"last_updated_timestamp", "desc"}, {"title", "asc"}, {"", ""}}}
	service, f := newFixture("", "GET", workflowPath, "", `{"data":[],"next_page_cursor":"another"}`)
	f.query.Set("per_page", "0")
	f.query.Set("cursor", cursor)
	f.query.Set("search_query", search)
	for i, pair := range options.OrderBy {
		f.query.Set(fmt.Sprintf("order_by[%d][0]", i), pair[0])
		f.query.Set(fmt.Sprintf("order_by[%d][1]", i), pair[1])
	}
	before, _ := json.Marshal(options)
	result, err := service.List(options)
	after, _ := json.Marshal(options)
	if err != nil || f.calls != 1 || f.body.closed != 1 || string(before) != string(after) || result.NextPageCursor == nil || *result.NextPageCursor != "another" {
		t.Fatal("query, caller data or cursor handling changed")
	}
	for _, options := range []*podworkflows.ListOptions{nil, {}, {OrderBy: [][2]string{}}} {
		service, f := newFixture("", "GET", workflowPath, "", `{}`)
		if _, err := service.List(options); err != nil || f.calls != 1 {
			t.Fatal("omitted query changed")
		}
	}
	empty, large := "", int64(9007199254740993)
	service, f = newFixture("", "GET", workflowPath, "", `{}`)
	f.query.Set("per_page", "9007199254740993")
	f.query.Set("cursor", "")
	f.query.Set("search_query", "")
	if _, err := service.List(&podworkflows.ListOptions{PerPage: &large, Cursor: &empty, SearchQuery: &empty}); err != nil {
		t.Fatal("explicit query values changed")
	}
}

func TestPODWorkflowsResponses(t *testing.T) {
	row := `{"workflow_guid":"first","root_member_id":9007199254740993,"is_enabled":false,"done_actions":[{"required":false,"options":[null,0,{"future":0.1234567890123456789}]}],"failed_actions":null}`
	for _, status := range []int{200, 201, 202} {
		for _, operation := range operations {
			path, payload := workflowPath, ""
			if operation.byID {
				path += "/synthetic"
			}
			if operation.write {
				payload = workflowBody
			}
			body := `{"data":` + row + `,"future":null}`
			if operation.name == "list" {
				body = `{"data":[` + row + `,{"workflow_guid":"second"}],"next_page_cursor":null,"total_items_count":9007199254740993,"future":false}`
			}
			if operation.name == "delete" {
				body = `{"status":false,"status_code":7,"is_success_status_code":false,"future":null}`
			}
			service, f := newFixture("", operation.method, path, payload, body)
			f.status = status
			raw, err := operation.call(service, "synthetic", json.RawMessage(payload))
			if err != nil || string(raw) != body || f.body.closed != 1 {
				t.Fatalf("%s response changed: %v", operation.name, err)
			}
		}
	}
	service, _ := newFixture("", "GET", workflowPath+"/synthetic", "", `{"data":`+row+`}`)
	result, err := service.Get("synthetic")
	if err != nil || string(result.Data["root_member_id"]) != "9007199254740993" || string(result.Data["is_enabled"]) != "false" || string(result.Data["failed_actions"]) != "null" || !strings.Contains(string(result.Data["done_actions"]), "0.1234567890123456789") {
		t.Fatal("workflow fields or precision changed")
	}
	service, _ = newFixture("", "GET", workflowPath, "", `{"data":[{"workflow_guid":"first"},{"workflow_guid":"second"}],"total_items_count":9007199254740993}`)
	page, err := service.List(nil)
	if err != nil || len(page.Data) != 2 || string(page.Data[1]["workflow_guid"]) != `"second"` || string(page.TotalItemsCount) != "9007199254740993" {
		t.Fatal("page order or count precision changed")
	}
	for _, body := range []string{`{}`, `{"data":null}`, `{"data":[]}`} {
		service, _ = newFixture("", "GET", workflowPath, "", body)
		page, err := service.List(nil)
		if err != nil || (page.Data == nil) == strings.Contains(body, "[]") {
			t.Fatal("empty/null/missing list data changed")
		}
	}
	for _, body := range []string{`{}`, `{"data":null}`, `{"data":{}}`} {
		service, _ = newFixture("", "GET", workflowPath+"/synthetic", "", body)
		result, err := service.Get("synthetic")
		if err != nil || (result.Data == nil) == strings.Contains(body, `"data":{}`) {
			t.Fatal("empty/null/missing workflow data changed")
		}
	}
	for _, body := range []string{`{}`, `{"status":null}`, `{"status":false}`, `{"status":true}`} {
		service, _ = newFixture("", "DELETE", workflowPath+"/synthetic", "", body)
		result, err := service.Delete("synthetic")
		if err != nil || (result.Status == nil) != (!strings.Contains(body, "true") && !strings.Contains(body, "false")) || result.Status != nil && *result.Status != strings.Contains(body, "true") {
			t.Fatal("deletion acknowledgment changed")
		}
	}
}

type readFailure struct{}

func (readFailure) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestPODWorkflowsErrors(t *testing.T) {
	for _, operation := range operations {
		path, payload := workflowPath, ""
		if operation.byID {
			path += "/synthetic"
		}
		if operation.write {
			payload = workflowBody
		}
		for _, status := range []int{302, 307, 308, 400, 404, 500} {
			service, f := newFixture("", operation.method, path, payload, "synthetic response")
			f.status = status
			redirects := 0
			service.Client.Client.CheckRedirect = func(*http.Request, []*http.Request) error { redirects++; return nil }
			_, err := operation.call(service, "synthetic", json.RawMessage(payload))
			var httpErr *podworkflows.HTTPError
			if !errors.Is(err, route4me.InvalidStatusCode) || !errors.As(err, &httpErr) || httpErr.StatusCode != status || string(httpErr.Body) != "synthetic response" || strings.Contains(err.Error(), "synthetic") || f.calls != 1 || f.body.closed != 1 || redirects != 0 {
				t.Fatal("status, closure or redirect refusal changed")
			}
		}
		invalidField := `{"data":[]}`
		if operation.name == "list" {
			invalidField = `{"data":[17]}`
		}
		if operation.name == "delete" {
			invalidField = `{"status":"true"}`
		}
		for _, body := range []string{"", "null", "[]", "17", "{", "{} {}", invalidField} {
			service, f := newFixture("", operation.method, path, payload, body)
			if _, err := operation.call(service, "synthetic", json.RawMessage(payload)); err == nil || f.body.closed != 1 {
				t.Fatal("invalid response accepted or left open")
			}
		}
		for _, status := range []int{200, 201, 500} {
			service, f := newFixture("", operation.method, path, payload, "partial")
			f.status = status
			f.body.Reader = io.MultiReader(f.body.Reader, readFailure{})
			_, err := operation.call(service, "synthetic", json.RawMessage(payload))
			if !errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, route4me.InvalidStatusCode) || f.calls != 1 || f.body.closed != 1 {
				t.Fatal("read error precedence changed")
			}
		}
		service, f := newFixture("", operation.method, path, payload, "")
		f.err = context.DeadlineExceeded
		_, err := operation.call(service, "synthetic", json.RawMessage(payload))
		var timeout interface{ Timeout() bool }
		if !errors.Is(err, context.DeadlineExceeded) || !errors.As(err, &timeout) || !timeout.Timeout() || f.calls != 1 || strings.Contains(err.Error(), "api_key") || strings.Contains(err.Error(), "synthetic") {
			t.Fatal("safe transport error changed")
		}
	}
}

func TestPODWorkflowsValidation(t *testing.T) {
	service, f := newFixture("", "GET", "", "", "")
	for _, id := range []string{"", " \t\n", ".", ".."} {
		for _, operation := range operations {
			if operation.byID {
				if _, err := operation.call(service, id, json.RawMessage(workflowBody)); err == nil {
					t.Fatal("invalid GUID accepted")
				}
			}
		}
	}
	for _, body := range []json.RawMessage{nil, json.RawMessage("null"), json.RawMessage("[]"), json.RawMessage("17"), json.RawMessage("{} {}"), json.RawMessage("\u00a0{}\u00a0")} {
		if _, err := service.Create(body); err == nil {
			t.Fatal("invalid create object accepted")
		}
		if _, err := service.Update("synthetic", body); err == nil {
			t.Fatal("invalid update object accepted")
		}
	}
	service.Client.BaseURL = ":invalid-private"
	if _, err := service.List(nil); err == nil || strings.Contains(err.Error(), "private") {
		t.Fatal("invalid URL accepted or rendered")
	}
	if f.calls != 0 {
		t.Fatal("invalid input reached transport")
	}
	for _, operation := range operations {
		if !operation.write {
			continue
		}
		path := workflowPath
		if operation.byID {
			path += "/synthetic"
		}
		service, _ := newFixture("", operation.method, path, `{}`, `{"data":{}}`)
		if _, err := operation.call(service, "synthetic", json.RawMessage(`{}`)); err != nil {
			t.Fatal("empty object changed")
		}
	}
}

func ExampleService_Create() {
	service, _ := newFixture("", "POST", workflowPath, `{"title":"Synthetic","is_enabled":false,"is_default":false,"done_actions":[],"failed_actions":[]}`, `{"data":{"workflow_guid":"synthetic-guid"}}`)
	result, err := service.Create(json.RawMessage(`{"title":"Synthetic","is_enabled":false,"is_default":false,"done_actions":[],"failed_actions":[]}`))
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("Workflow:", string(result.Data["workflow_guid"]))
	// Output: Workflow: "synthetic-guid"
}

func ExampleService_List() {
	service, _ := newFixture("", "GET", workflowPath, "", `{"data":[{"workflow_guid":"synthetic-guid"}],"next_page_cursor":"synthetic-cursor","total_items_count":1}`)
	page, err := service.List(nil)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("Workflows:", len(page.Data))
	fmt.Println("Next cursor:", *page.NextPageCursor)
	// Output:
	// Workflows: 1
	// Next cursor: synthetic-cursor
}

func ExampleService_Get() {
	service, _ := newFixture("", "GET", workflowPath+"/synthetic-guid", "", `{"data":{"title":"Synthetic","done_actions":[]}}`)
	result, err := service.Get("synthetic-guid")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("Title:", string(result.Data["title"]))
	// Output: Title: "Synthetic"
}

func ExampleService_Update() {
	service, _ := newFixture("", "PUT", workflowPath+"/synthetic-guid", `{"is_enabled":false,"done_actions":[]}`, `{"data":{"is_enabled":false,"done_actions":[]}}`)
	result, err := service.Update("synthetic-guid", json.RawMessage(`{"is_enabled":false,"done_actions":[]}`))
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("Enabled:", string(result.Data["is_enabled"]))
	// Output: Enabled: false
}

func ExampleService_Delete() {
	service, _ := newFixture("", "DELETE", workflowPath+"/synthetic-guid", "", `{"status":true}`)
	result, err := service.Delete("synthetic-guid")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("Acknowledged:", result.Status != nil && *result.Status)
	// Output: Acknowledged: true
}
