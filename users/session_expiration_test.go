package users_test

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
	"github.com/route4me/route4me-go-sdk/users"
)

func expirationFixture(guid, id string, status int, payload string) (*users.Service, *int, *appLicenseBody) {
	client := route4me.NewClientWithOptions("synthetic +&", 0, "https://api.route4me.com")
	body := &appLicenseBody{Reader: strings.NewReader(payload)}
	calls := 0
	client.Client.Transport = userReadTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		query := url.Values{"api_key": {"synthetic +&"}, "session_guid": {guid}, "user_id": {id}, "format": {"json"}}
		if calls != 1 || req.Method != http.MethodGet || req.URL.Scheme != "https" || req.URL.Host != "api.route4me.com" ||
			req.URL.Path != "/datafeed/session/expire_session.php" || !reflect.DeepEqual(req.URL.Query(), query) ||
			req.Body != nil || req.GetBody != nil {
			return nil, errors.New("unexpected expiration request")
		}
		return &http.Response{StatusCode: status, Header: http.Header{"Location": {"https://unused.invalid/"}}, Body: body, Request: req}, nil
	})
	return &users.Service{Client: client}, &calls, body
}

func TestExpireSession(t *testing.T) {
	const guid = "session +&/?雪"
	for _, tc := range []struct {
		status  int
		payload string
	}{{200, ""}, {200, "opaque\x00reply"}, {307, "redirect"}, {400, "rejected"}} {
		service, calls, body := expirationFixture(guid, "9007199254740993", tc.status, tc.payload)
		got, err := service.ExpireSession(guid, 9007199254740993)
		if string(got) != tc.payload || *calls != 1 || !body.closed ||
			(tc.status == 200 && err != nil) || (tc.status != 200 && !errors.Is(err, route4me.InvalidStatusCode)) {
			t.Fatalf("unexpected expiration response for %d", tc.status)
		}
	}
	service, _, body := expirationFixture(guid, "17", 200, "")
	body.Reader = io.MultiReader(strings.NewReader("part"), appLicenseReadError{})
	got, err := service.ExpireSession(guid, 17)
	if string(got) != "part" || !errors.Is(err, io.ErrUnexpectedEOF) || !body.closed {
		t.Fatal("partial response was lost")
	}
	service, calls, _ := expirationFixture("", "", 200, "")
	if _, err := service.ExpireSession("", 17); err == nil {
		t.Fatal("missing session accepted")
	}
	if _, err := service.ExpireSession(guid, 0); err == nil {
		t.Fatal("missing user accepted")
	}
	service.Client.APIKey = ""
	if _, err := service.ExpireSession(guid, 17); err == nil || *calls != 0 {
		t.Fatal("invalid request reached transport")
	}
}

func ExampleService_ExpireSession() {
	service, _, _ := expirationFixture("example-session", "17", 200, "")
	_, err := service.ExpireSession("example-session", 17)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("Request completed")
	// Output: Request completed
}
