package users_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/users"
)

var oaDetails = []struct {
	name, method, path string
	call               func(*users.OAService, string, string) (*users.OAResponse, error)
}{
	{"GetAdmin", "GET", "/api/v1/user/admins/r%2F1%3F%23", func(s *users.OAService, id, _ string) (*users.OAResponse, error) {
		return s.GetAdmin(id)
	}},
	{"GetAffiliate", "GET", "/api/v1/user/affiliates/r%2F1%3F%23", func(s *users.OAService, id, _ string) (*users.OAResponse, error) {
		return s.GetAffiliate(id)
	}},
	{"GetParticipant", "GET", "/api/v1/user/participants/r%2F1%3F%23", func(s *users.OAService, id, _ string) (*users.OAResponse, error) {
		return s.GetParticipant(id)
	}},
	{"GetVendor", "GET", "/api/v1/user/vendors/r%2F1%3F%23", func(s *users.OAService, id, _ string) (*users.OAResponse, error) {
		return s.GetVendor(id)
	}},
	{"GetParticipantConnection", "GET", "/api/v1/user/participants/r%2F1%3F%23/telematics-connection/c%252F1", (*users.OAService).GetParticipantConnection},
	{"DeleteParticipantConnection", "DELETE", "/api/v1/user/participants/r%2F1%3F%23/telematics-connection/c%252F1", (*users.OAService).DeleteParticipantConnection},
}

func oaDetailFixture(method, path string, status int) (*users.OAService, *int, *appLicenseBody) {
	const key = "example key+?"
	service := users.NewOAServiceWithOptions(key, 0, "https://example.invalid/base")
	calls := 0
	body := &appLicenseBody{Reader: strings.NewReader(`{"data":{"user_id":"sample","unknown":9007199254740993}}`)}
	service.Client.Client.Transport = userReadTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		contentType := ""
		if method == http.MethodDelete {
			contentType = "application/json"
		}
		if calls != 1 || r.Method != method || r.URL.Host != "example.invalid" || r.URL.EscapedPath() != "/base"+path ||
			r.URL.RawQuery != (url.Values{"api_key": {key}}).Encode() || r.Header.Get("Accept") != "application/json" ||
			r.Header.Get("Content-Type") != contentType || r.Body != nil {
			return nil, errors.New("unexpected OA account request")
		}
		return &http.Response{StatusCode: status, Header: http.Header{"Location": {"https://unused.invalid/path"}}, Body: body, Request: r}, nil
	})
	return service, &calls, body
}

func TestOAAccountDetailRequests(t *testing.T) {
	for _, operation := range oaDetails {
		for _, code := range []int{200, 302, 307, 404} {
			service, calls, body := oaDetailFixture(operation.method, operation.path, code)
			result, err := operation.call(service, "r/1?#", "c%2F1")
			if result == nil || result.StatusCode != code || string(result.Body) != `{"data":{"user_id":"sample","unknown":9007199254740993}}` ||
				*calls != 1 || !body.closed || (code == 200 && err != nil) || (code != 200 && !errors.Is(err, route4me.InvalidStatusCode)) {
				t.Fatalf("%s: unexpected response for status %d", operation.name, code)
			}
		}
	}
}

func TestOAAccountDetailValidation(t *testing.T) {
	for _, operation := range oaDetails {
		service, calls, _ := oaDetailFixture(operation.method, operation.path, 200)
		for _, invalid := range []string{"", ".", ".."} {
			if result, err := operation.call(service, invalid, "conn"); result != nil || err == nil {
				t.Fatal("invalid account ID accepted")
			}
			if strings.Contains(operation.path, "telematics-connection") {
				if result, err := operation.call(service, "user", invalid); result != nil || err == nil {
					t.Fatal("invalid connection ID accepted")
				}
			}
		}
		service.Client.APIKey = ""
		if result, err := operation.call(service, "user", "conn"); result != nil || err == nil || *calls != 0 {
			t.Fatal("invalid request reached transport")
		}
	}
}

func ExampleOAService_GetAdmin() {
	service, _, _ := oaDetailFixture("GET", "/api/v1/user/admins/sample", 200)
	printOAUser(service.GetAdmin("sample"))
	// Output: sample
}

func ExampleOAService_GetAffiliate() {
	service, _, _ := oaDetailFixture("GET", "/api/v1/user/affiliates/sample", 200)
	printOAUser(service.GetAffiliate("sample"))
	// Output: sample
}

func ExampleOAService_GetParticipant() {
	service, _, _ := oaDetailFixture("GET", "/api/v1/user/participants/sample", 200)
	printOAUser(service.GetParticipant("sample"))
	// Output: sample
}

func ExampleOAService_GetVendor() {
	service, _, _ := oaDetailFixture("GET", "/api/v1/user/vendors/sample", 200)
	printOAUser(service.GetVendor("sample"))
	// Output: sample
}

func ExampleOAService_GetParticipantConnection() {
	service, _, _ := oaDetailFixture("GET", "/api/v1/user/participants/sample/telematics-connection/conn", 200)
	result, err := service.GetParticipantConnection("sample", "conn")
	if err == nil {
		fmt.Println(result.StatusCode)
	}
	// Output: 200
}

func ExampleOAService_DeleteParticipantConnection() {
	service, _, _ := oaDetailFixture("DELETE", "/api/v1/user/participants/sample/telematics-connection/conn", 200)
	result, err := service.DeleteParticipantConnection("sample", "conn")
	if err == nil {
		fmt.Println(result.StatusCode)
	}
	// Output: 200
}
