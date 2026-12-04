package users_test

import (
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
	"github.com/route4me/route4me-go-sdk/users"
)

type memberEditFixture struct {
	baseURL               *url.URL
	method, path, payload string
	query                 url.Values
	status                int
	headers               http.Header
	body                  *appLicenseBody
	transportError        error
	calls                 int
}

// This fixture validates one complete request without delegating to a network.
func (fixture *memberEditFixture) RoundTrip(request *http.Request) (*http.Response, error) {
	fixture.calls++
	if fixture.calls != 1 || request.Method != fixture.method || request.URL.Scheme != fixture.baseURL.Scheme ||
		request.URL.Host != fixture.baseURL.Host || request.URL.EscapedPath() != fixture.baseURL.EscapedPath()+fixture.path ||
		!reflect.DeepEqual(request.URL.Query(), fixture.query) || request.Header.Get("Content-Type") != "application/json" || request.Body == nil {
		return nil, errors.New("unexpected member edit request")
	}
	defer request.Body.Close()
	body, err := io.ReadAll(request.Body)
	if err != nil || request.ContentLength != int64(len(body)) {
		return nil, errors.New("unexpected member edit body length")
	}
	got, err := teamWriteJSON(strings.NewReader(string(body)))
	if err != nil {
		return nil, err
	}
	want, err := teamWriteJSON(strings.NewReader(fixture.payload))
	if err != nil || !reflect.DeepEqual(got, want) {
		return nil, errors.New("unexpected member edit fields or JSON types")
	}
	if fixture.transportError != nil {
		return nil, fixture.transportError
	}
	return &http.Response{StatusCode: fixture.status, Header: fixture.headers, Body: fixture.body, Request: request}, nil
}

func newMemberEditFixture(path, payload, response string) (*users.Service, *memberEditFixture) {
	baseURL, err := url.Parse("https://example.invalid/custom")
	if err != nil {
		panic(err)
	}
	fixture := &memberEditFixture{
		baseURL: baseURL, method: http.MethodPut, path: path, payload: payload, status: http.StatusOK,
		query: url.Values{"api_key": {"synthetic +&?=key"}}, body: &appLicenseBody{Reader: strings.NewReader(response)},
	}
	client := route4me.NewClientWithOptions("synthetic +&?=key", 9*time.Second, baseURL.String())
	client.Client.Transport = fixture
	return &users.Service{Client: client}, fixture
}

func TestLegacyMemberEditRequest(t *testing.T) {
	fields := users.LegacyMemberFields{
		"member_id": json.RawMessage(`9007199254740993`), "member_phone": json.RawMessage(`"synthetic +&?=\"雪"`),
		"empty": json.RawMessage(`""`), "zero": json.RawMessage(`0`), "flag": json.RawMessage(`false`),
		"nullable": json.RawMessage(`null`), "extension": json.RawMessage(`{"items":[9007199254740995,null]}`),
	}
	const payload = `{"member_id":9007199254740993,"member_phone":"synthetic +&?=\"雪","empty":"","zero":0,"flag":false,"nullable":null,"extension":{"items":[9007199254740995,null]}}`
	before, err := json.Marshal(fields)
	if err != nil {
		t.Fatal("invalid fixture fields")
	}
	for _, baseURL := range []string{route4me.BaseURL, "https://example.invalid/custom"} {
		service, fixture := newMemberEditFixture("/api/member/view_users.php", payload, "raw reply")
		fixture.baseURL, err = url.Parse(baseURL)
		if err != nil {
			t.Fatal("invalid fixture URL")
		}
		service.Client.BaseURL = baseURL
		client, httpClient := service.Client, service.Client.Client
		body, err := service.EditLegacyMember(fields)
		after, marshalErr := json.Marshal(fields)
		if err != nil || string(body) != "raw reply" || fixture.calls != 1 || !fixture.body.closed || marshalErr != nil || string(before) != string(after) {
			t.Fatal("legacy member request or input ownership changed")
		}
		if service.Client != client || client.Client != httpClient || httpClient.Transport != fixture || httpClient.Timeout != 9*time.Second ||
			client.BaseURL != baseURL || client.APIKey != "synthetic +&?=key" {
			t.Fatal("configured member client changed")
		}
	}
	for _, fields := range []users.LegacyMemberFields{nil, {}, {"member_phone": json.RawMessage(`"synthetic"`)}, {"member_id": json.RawMessage(`{`)}} {
		service, fixture := newMemberEditFixture("/api/member/view_users.php", "", "")
		if body, err := service.EditLegacyMember(fields); body != nil || err == nil || fixture.calls != 0 {
			t.Fatal("invalid member input reached transport")
		}
	}
}

func TestLegacyMemberEditResponsesAndErrors(t *testing.T) {
	fields := users.LegacyMemberFields{"member_id": json.RawMessage(`"9007199254740993"`)}
	const payload = `{"member_id":"9007199254740993"}`
	for _, response := range []string{"", "plain reply\n", `{"status":false}`, "{unverified JSON", "\x00\xffbytes"} {
		service, fixture := newMemberEditFixture("/api/member/view_users.php", payload, response)
		if body, err := service.EditLegacyMember(fields); err != nil || string(body) != response || fixture.calls != 1 || !fixture.body.closed {
			t.Fatal("legacy member raw response changed")
		}
	}
	for _, status := range []int{201, 202, 204, 403, 500} {
		service, fixture := newMemberEditFixture("/api/member/view_users.php", payload, "synthetic refusal")
		fixture.status = status
		if body, err := service.EditLegacyMember(fields); err != route4me.InvalidStatusCode || string(body) != "synthetic refusal" || fixture.calls != 1 || !fixture.body.closed {
			t.Fatal("legacy member HTTP error changed")
		}
	}
	for _, status := range []int{200, 500} {
		service, fixture := newMemberEditFixture("/api/member/view_users.php", payload, "")
		fixture.status = status
		fixture.body.Reader = io.MultiReader(strings.NewReader("partial"), appLicenseReadError{})
		if body, err := service.EditLegacyMember(fields); !errors.Is(err, io.ErrUnexpectedEOF) || string(body) != "partial" || fixture.calls != 1 || !fixture.body.closed {
			t.Fatal("legacy member partial bytes, read error or closure changed")
		}
	}
	service, fixture := newMemberEditFixture("/api/member/view_users.php", payload, "")
	failure := errors.New("synthetic transport failure")
	fixture.transportError = failure
	if body, err := service.EditLegacyMember(fields); body != nil || !errors.Is(err, failure) || fixture.calls != 1 ||
		strings.Contains(err.Error(), "api_key") || strings.Contains(err.Error(), "example.invalid") {
		t.Fatal("legacy member transport failure lost its cause or exposed the URL")
	}
}

func TestLegacyMemberEditRedirect(t *testing.T) {
	fields := users.LegacyMemberFields{"member_id": json.RawMessage(`17`)}
	service, fixture := newMemberEditFixture("/api/member/view_users.php", `{"member_id":17}`, "redirect reply")
	fixture.status = http.StatusTemporaryRedirect
	fixture.headers = http.Header{"Location": {"https://example.invalid/api.v4/user.php"}}
	client := service.Client.Client
	redirectCalls := 0
	original := errors.New("synthetic caller redirect policy")
	client.CheckRedirect = func(*http.Request, []*http.Request) error { redirectCalls++; return original }
	body, err := service.EditLegacyMember(fields)
	if err != route4me.InvalidStatusCode || string(body) != "redirect reply" || fixture.calls != 1 || !fixture.body.closed || redirectCalls != 0 ||
		service.Client.Client != client || client.CheckRedirect == nil || client.CheckRedirect(&http.Request{}, nil) != original || redirectCalls != 1 {
		t.Fatal("legacy write was replayed or caller redirect policy changed")
	}
}

func TestMemberEditCanonical(t *testing.T) {
	input := &users.Member{ID: 9007199254740993, MemberBase: users.MemberBase{Phone: "synthetic +&?=phone"}}
	const payload = `{"member_id":"9007199254740993","member_phone":"synthetic +&?=phone"}`
	for _, failure := range []string{"", "http", "api", "json", "read", "transport"} {
		t.Run(failure, func(t *testing.T) {
			service, fixture := newMemberEditFixture("/api.v4/user.php", payload, `{"member_id":"9007199254740993","member_phone":"updated","OWNER_MEMBER_ID":"17"}`)
			fixture.query.Set("format", "json")
			transportErr := errors.New("synthetic transport failure")
			switch failure {
			case "http":
				fixture.status = 500
				fixture.body.Reader = strings.NewReader("synthetic failure")
			case "api":
				fixture.status = 403
				fixture.body.Reader = strings.NewReader(`{"errors":["synthetic refusal"]}`)
			case "json":
				fixture.body.Reader = strings.NewReader("{")
			case "read":
				fixture.body.Reader = appLicenseReadError{}
			case "transport":
				fixture.transportError = transportErr
			}
			before := *input
			member, err := service.Edit(input)
			if member == nil || member == input || *input != before || fixture.calls != 1 || (failure != "transport" && !fixture.body.closed) {
				t.Fatal("canonical edit request, input or response ownership changed")
			}
			switch failure {
			case "":
				if err != nil || member.ID != input.ID || member.Phone != "updated" || member.OwnerID != 17 {
					t.Fatal("canonical edit response changed")
				}
			case "http":
				if err != route4me.InvalidStatusCode {
					t.Fatal("canonical edit HTTP error changed")
				}
			case "api":
				if err == nil || err.Error() != "synthetic refusal" {
					t.Fatal("canonical edit API error changed")
				}
			case "json":
				var syntax *json.SyntaxError
				if !errors.As(err, &syntax) {
					t.Fatal("canonical edit JSON error changed")
				}
			case "read":
				if !errors.Is(err, io.ErrUnexpectedEOF) {
					t.Fatal("canonical edit read error changed")
				}
			case "transport":
				if !errors.Is(err, transportErr) {
					t.Fatal("canonical edit transport error changed")
				}
			}
		})
	}
}

func ExampleService_EditLegacyMember() {
	// The fixture supplies a synthetic response without contacting a provider.
	// An application initializes users.Service.Client with a route4me.Client.
	service, _ := newMemberEditFixture("/api/member/view_users.php", `{"member_id":101,"member_phone":"synthetic phone"}`, "synthetic reply")
	body, err := service.EditLegacyMember(users.LegacyMemberFields{
		"member_id": json.RawMessage(`101`), "member_phone": json.RawMessage(`"synthetic phone"`),
	})
	if err != nil {
		fmt.Println("Legacy member edit request failed")
		return
	}
	// The published examples do not establish a response schema or success flag.
	fmt.Println("Raw response:", string(body))
	// Output: Raw response: synthetic reply
}

func ExampleService_Edit() {
	service, fixture := newMemberEditFixture("/api.v4/user.php", `{"member_id":"101","member_phone":"synthetic phone"}`, `{"member_id":"101","member_phone":"synthetic phone"}`)
	fixture.query.Set("format", "json")
	member, err := service.Edit(&users.Member{ID: 101, MemberBase: users.MemberBase{Phone: "synthetic phone"}})
	if err != nil {
		fmt.Println("Member edit failed")
		return
	}
	fmt.Println("Returned member:", member.ID)
	// Output: Returned member: 101
}
