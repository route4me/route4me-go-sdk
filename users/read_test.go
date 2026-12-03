package users_test

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/users"
)

type userReadTransport func(*http.Request) (*http.Response, error)

func (transport userReadTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

func userReadService(t *testing.T, path string, query url.Values, status int, body string) *users.Service {
	t.Helper()
	query.Set("api_key", "example-key")
	query.Set("format", "json")
	client := route4me.NewClientWithOptions("example-key", route4me.DefaultTimeout, "https://example.invalid")
	client.Client.Transport = userReadTransport(func(request *http.Request) (*http.Response, error) {
		if request.Method != http.MethodGet || request.URL.Host != "example.invalid" || request.URL.Path != path {
			t.Fatalf("unexpected request: %s %s", request.Method, request.URL.Path)
		}
		if got := request.URL.Query(); !reflect.DeepEqual(got, query) {
			t.Errorf("query = %v, want %v", got, query)
		}
		if request.Body != nil {
			data, err := io.ReadAll(request.Body)
			if err != nil || len(data) != 0 {
				t.Errorf("GET body = %q, error = %v", data, err)
			}
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})
	return &users.Service{Client: client}
}

func TestUserReadsSession(t *testing.T) {
	for _, expected := range []bool{true, false} {
		body := `{"authenticated":false}`
		if expected {
			body = `{"authenticated":true}`
		}
		service := userReadService(t, "/datafeed/session/validate_session.php",
			url.Values{"session_guid": {"session +/?&="}, "member_id": {"42"}}, http.StatusOK, body)
		got, err := service.ValidateSession("session +/?&=", 42)
		if err != nil || got != expected {
			t.Errorf("ValidateSession = %v, %v; want %v, nil", got, err, expected)
		}
	}
}

func TestUserReadsV4(t *testing.T) {
	t.Run("single member", func(t *testing.T) {
		service := userReadService(t, "/api.v4/user.php", url.Values{"member_id": {"42"}}, http.StatusOK,
			`{"member_id":"42","OWNER_MEMBER_ID":"7","member_first_name":"Sam","member_phone":"555-0100","READONLY_USER":"TRUE"}`)
		member, err := service.GetUserByID(42)
		if err != nil {
			t.Fatal(err)
		}
		if member.ID != 42 || member.OwnerID != 7 || member.FirstName != "Sam" || member.Phone != "555-0100" || !bool(member.ReadOnly) {
			t.Errorf("member fields were not decoded: %#v", member)
		}
	})
	t.Run("results envelope", func(t *testing.T) {
		service := userReadService(t, "/api.v4/user.php", url.Values{}, http.StatusOK,
			`{"results":[{"member_id":"42","member_first_name":"Sam"},{"member_id":"43","member_first_name":"Pat"}],"total":2}`)
		members, err := service.GetSubusers()
		if err != nil || len(members) != 2 {
			t.Fatalf("GetSubusers = %v, %v", members, err)
		}
		if members[0].ID != 42 || members[1].ID != 43 || members[1].FirstName != "Pat" {
			t.Error("unexpected member list")
		}
	})
	t.Run("empty results", func(t *testing.T) {
		service := userReadService(t, "/api.v4/user.php", url.Values{}, http.StatusOK, `{"results":[],"total":0}`)
		members, err := service.GetSubusers()
		if err != nil || len(members) != 0 {
			t.Fatalf("GetSubusers = %v, %v", members, err)
		}
	})
}

func TestUserReadsLegacyList(t *testing.T) {
	limit, offset := 10, 0
	service := userReadService(t, "/api/member/view_users.php", url.Values{"limit": {"10"}, "offset": {"0"}}, http.StatusOK,
		`[{"member_id":"42","member_first_name":"Sam","member_last_name":"Example","member_email":"sam@example.invalid","account_type_id":"1","member_type":"SUB_ACCOUNT_DRIVER","phone_number":"555-0100","readonly_user":"1","show_superuser_addresses":true,"hashed_member_id":"example-hash"}]`)
	members, err := service.GetUsers(&users.UserListQuery{Limit: &limit, Offset: &offset})
	if err != nil || len(members) != 1 {
		t.Fatalf("GetUsers = %v, %v", members, err)
	}
	member := members[0]
	if member.ID != "42" || member.FirstName != "Sam" || member.Type != users.SubAccountDriver || member.PhoneNumber != "555-0100" || member.ReadOnlyUser != "1" || !member.ShowSuperuserAddresses || member.HashedMemberID != "example-hash" {
		t.Error("legacy user fields were not decoded")
	}
	service = userReadService(t, "/api/member/view_users.php", url.Values{}, http.StatusOK, `[]`)
	members, err = service.GetUsers(nil)
	if err != nil || len(members) != 0 {
		t.Fatalf("empty GetUsers = %v, %v", members, err)
	}
}

func TestUserReadsErrors(t *testing.T) {
	operations := []struct {
		name string
		call func(*users.Service) error
	}{
		{"ValidateSession", func(service *users.Service) error {
			_, err := service.ValidateSession("example-session", 42)
			return err
		}},
		{"GetUserByID", func(service *users.Service) error { _, err := service.GetUserByID(42); return err }},
		{"GetSubusers", func(service *users.Service) error { _, err := service.GetSubusers(); return err }},
		{"GetUsers", func(service *users.Service) error { _, err := service.GetUsers(nil); return err }},
	}
	transportError := errors.New("synthetic transport failure")
	cases := []struct {
		name   string
		status int
		body   string
		err    error
		want   string
	}{
		{name: "transport", err: transportError},
		{name: "API", status: http.StatusBadRequest, body: `{"errors":["request failed"]}`, want: "request failed"},
		{name: "HTTP", status: http.StatusBadGateway, body: "gateway failed"},
		{name: "JSON", status: http.StatusOK, body: "{"},
	}
	for _, operation := range operations {
		for _, test := range cases {
			t.Run(operation.name+"/"+test.name, func(t *testing.T) {
				client := route4me.NewClientWithOptions("example-key", route4me.DefaultTimeout, "https://example.invalid")
				client.Client.Transport = userReadTransport(func(*http.Request) (*http.Response, error) {
					if test.err != nil {
						return nil, test.err
					}
					return &http.Response{StatusCode: test.status, Body: io.NopCloser(strings.NewReader(test.body)), Header: make(http.Header)}, nil
				})
				err := operation.call(&users.Service{Client: client})
				if err == nil {
					t.Fatal("expected error")
				}
				if test.err != nil && !errors.Is(err, test.err) {
					t.Errorf("transport error = %v, want %v", err, test.err)
				}
				if test.want != "" && err.Error() != test.want {
					t.Errorf("API error = %v, want %q", err, test.want)
				}
				if test.name == "HTTP" && err != route4me.InvalidStatusCode {
					t.Errorf("HTTP error = %v, want InvalidStatusCode", err)
				}
			})
		}
	}
}
