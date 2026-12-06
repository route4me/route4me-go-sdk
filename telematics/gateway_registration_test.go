package telematics_test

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
	"github.com/route4me/route4me-go-sdk/telematics"
)

type registrationTransport func(*http.Request) (*http.Response, error)

func (transport registrationTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

func registrationFixture(member string, status int, payload string) (*telematics.GatewayService, *int) {
	s := telematics.NewGatewayService("different-synthetic-token")
	calls := 0
	s.Client.Transport = registrationTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		want := url.Values{"api_key": {"example +&"}, "member_id": {member}, "is_virtual": {"true"}}
		if calls != 1 || r.Method != http.MethodGet || r.URL.Scheme != "https" || r.URL.Host != "production-api-telematics.route4me.com" ||
			r.URL.Path != "/api" || !reflect.DeepEqual(r.URL.Query(), want) || r.Header.Get("Accept") != "text/html" || r.Body != nil {
			return nil, errors.New("unexpected vendor registration")
		}
		return &http.Response{StatusCode: status, Header: http.Header{"Location": {"https://unused.invalid/"}}, Body: io.NopCloser(strings.NewReader(payload)), Request: r}, nil
	})
	return s, &calls
}

func TestGatewayVendorRegistration(t *testing.T) {
	const payload = `{"api_token":"synthetic-registration","created_at":"created","updated_at":"updated","id":9007199254740993}`
	s, calls := registrationFixture("9007199254740993", 200, payload)
	result, err := s.RegisterVirtualVendorAccount("example +&", 9007199254740993)
	if err != nil || result == nil || result.ID.String() != "9007199254740993" || result.APIToken != "synthetic-registration" ||
		result.CreatedAt != "created" || result.UpdatedAt != "updated" || *calls != 1 {
		t.Fatal("registration response or request changed")
	}
	for _, tc := range []struct {
		status int
		body   string
	}{{200, "null"}, {200, "{}"}, {200, "invalid"}, {307, "redirect"}, {422, "private failure"}} {
		s, calls = registrationFixture("17", tc.status, tc.body)
		got, err := s.RegisterVirtualVendorAccount("example +&", 17)
		if err == nil || got != nil || *calls != 1 || strings.Contains(err.Error(), tc.body) ||
			(tc.status >= 300 && !errors.Is(err, route4me.InvalidStatusCode)) {
			t.Fatalf("unexpected failure handling for %d", tc.status)
		}
	}
	s, calls = registrationFixture("17", 200, payload)
	if _, err := s.RegisterVirtualVendorAccount("", 17); err == nil {
		t.Fatal("missing API key accepted")
	}
	if _, err := s.RegisterVirtualVendorAccount("example +&", 0); err == nil || *calls != 0 {
		t.Fatal("invalid member reached transport")
	}
}

func ExampleGatewayService_RegisterVirtualVendorAccount() {
	s, _ := registrationFixture("17", 200, `{"api_token":"synthetic-registration","id":41}`)
	account, err := s.RegisterVirtualVendorAccount("example +&", 17)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(account.ID)
	// Output: 41
}
