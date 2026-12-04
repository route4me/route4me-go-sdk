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

func customNoteTypeFixture(payload, reply string, code int) (*routing.V5Service, *int, *routeStatusBody) {
	service := routing.NewV5Service("sample +/")
	calls := 0
	body := &routeStatusBody{Reader: strings.NewReader(reply)}
	service.Client.Client.Transport = calendarTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.URL.Scheme+"://"+req.URL.Host+req.URL.Path != "https://wh.route4me.com/modules/api/v5.0/custom-note-type" ||
			!reflect.DeepEqual(req.URL.Query(), url.Values{"api_key": {"sample +/"}}) {
			return nil, errors.New("unexpected note type endpoint")
		}
		if payload == "" {
			if req.Method != http.MethodGet || req.Body != nil {
				return nil, errors.New("unexpected note type list request")
			}
		} else {
			if req.Method != http.MethodPost || req.Body == nil || req.Header.Get("Content-Type") != "application/json" {
				return nil, errors.New("unexpected note type create request")
			}
			defer req.Body.Close()
			data, err := io.ReadAll(req.Body)
			if err != nil || string(data) != payload {
				return nil, errors.New("unexpected note type JSON")
			}
		}
		return &http.Response{StatusCode: code, Header: http.Header{"Location": {"/unexpected"}}, Body: body, Request: req}, nil
	})
	return service, &calls, body
}

func TestCustomNoteTypesRead(t *testing.T) {
	const reply = `[{"note_custom_type_id":9007199254740993,"note_custom_type":"Gate","root_owner_member_id":9007199254740995,"note_custom_type_values":["B","A","B"]}]`
	service, calls, body := customNoteTypeFixture("", reply, 200)
	result, err := service.GetCustomNoteTypes()
	if err != nil || len(result) != 1 || result[0].ID != "9007199254740993" || result[0].OwnerMemberID != "9007199254740995" ||
		result[0].Name != "Gate" || !reflect.DeepEqual(result[0].Values, []string{"B", "A", "B"}) || *calls != 1 || !body.closed {
		t.Fatalf("unexpected note types: %+v, %v", result, err)
	}
	for _, tc := range []struct {
		reply string
		isNil bool
	}{{"[]", false}, {"null", true}} {
		service, _, _ := customNoteTypeFixture("", tc.reply, 200)
		got, err := service.GetCustomNoteTypes()
		if err != nil || len(got) != 0 || (got == nil) != tc.isNil {
			t.Fatalf("list response %q returned %+v, %v", tc.reply, got, err)
		}
	}
}

func TestCustomNoteTypesCreate(t *testing.T) {
	for _, tc := range []struct {
		values  []string
		payload string
		reply   string
	}{
		{nil, `{"type":"Gate"}`, `{"result":"ok","affected":1}`},
		{[]string{}, `{"type":"Gate","values":[]}`, `{"type":"Gate","values":[]}`},
		{[]string{"北", "", "北"}, `{"type":"Gate","values":["北","","北"]}`, `{"future":9007199254740993}`},
	} {
		service, calls, body := customNoteTypeFixture(tc.payload, tc.reply, 200)
		result, err := service.CreateCustomNoteType("Gate", tc.values)
		if err != nil || string(result) != tc.reply || *calls != 1 || !body.closed {
			t.Fatalf("unexpected note type acknowledgment %s, %v", result, err)
		}
	}
}

func TestCustomNoteTypesErrors(t *testing.T) {
	for _, tc := range []struct {
		code  int
		reply string
	}{{307, "redirect"}, {406, "rejected"}, {200, "[]"}, {200, "{"}} {
		service, calls, body := customNoteTypeFixture(`{"type":"Gate"}`, tc.reply, tc.code)
		if _, err := service.CreateCustomNoteType("Gate", nil); err == nil || *calls != 1 || !body.closed ||
			errors.Is(err, route4me.InvalidStatusCode) != (tc.code != 200) {
			t.Fatalf("status %d returned %v (calls %d)", tc.code, err, *calls)
		}
	}
	service, calls, _ := customNoteTypeFixture("", "{}", 200)
	if _, err := service.CreateCustomNoteType("", nil); err == nil || *calls != 0 {
		t.Fatal("submitted unnamed type")
	}
	if _, err := service.GetCustomNoteTypes(); err == nil {
		t.Fatal("accepted a list response object")
	}
}

func ExampleV5Service_GetCustomNoteTypes() {
	service, _, _ := customNoteTypeFixture("", `[{"note_custom_type":"Gate","note_custom_type_values":["open","closed"]}]`, 200)
	types, err := service.GetCustomNoteTypes()
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, noteType := range types {
		fmt.Println(noteType.Name, noteType.Values)
	}
	// Output: Gate [open closed]
}

func ExampleV5Service_CreateCustomNoteType() {
	service, _, _ := customNoteTypeFixture(`{"type":"Gate","values":["open","closed"]}`, `{"result":"ok","affected":1}`, 200)
	result, err := service.CreateCustomNoteType("Gate", []string{"open", "closed"})
	fmt.Println(string(result), err)
	// Output: {"result":"ok","affected":1} <nil>
}
