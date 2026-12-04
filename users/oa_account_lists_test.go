package users_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/users"
)

const oaListBody = `{"data":[{"unknown":9007199254740993}],"metadata":{"total":1}}`

func oaListFixture(path string, params url.Values, code int) (*users.OAService, *int, *appLicenseBody) {
	return oaReadFixture(path, params, code, oaListBody)
}

func oaReadFixture(path string, params url.Values, code int, response string) (*users.OAService, *int, *appLicenseBody) {
	const key = "synthetic +&/"
	service := users.NewOAServiceWithOptions(key, 0, "https://example.invalid/base")
	calls := 0
	body := &appLicenseBody{Reader: strings.NewReader(response)}
	service.Client.Client.Transport = userReadTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		query := url.Values{"api_key": {key}}
		for name, values := range params {
			query[name] = values
		}
		if calls != 1 || r.Method != http.MethodGet || r.URL.Host != "example.invalid" || r.URL.EscapedPath() != "/base/api/v1/user/"+path ||
			r.URL.RawQuery != query.Encode() || r.Header.Get("Accept") != "application/json" || r.Header.Get("Content-Type") != "" || r.Body != nil {
			return nil, errors.New("unexpected OA list request")
		}
		return &http.Response{StatusCode: code, Header: http.Header{"Location": {"https://unused.invalid/"}}, Body: body, Request: r}, nil
	})
	return service, &calls, body
}

func TestOAAccountListRequests(t *testing.T) {
	zero, limit := int64(0), int64(9007199254740993)
	for _, tc := range []struct {
		path  string
		query url.Values
		call  func(*users.OAService) (*users.OAResponse, error)
	}{
		{"admins", nil, (*users.OAService).ListAdmins},
		{"admins/active", nil, (*users.OAService).ListActiveAdmins},
		{"affiliates/active", nil, (*users.OAService).ListActiveAffiliates},
		{"affiliates", nil, func(s *users.OAService) (*users.OAResponse, error) {
			return s.ListAffiliates(nil)
		}},
		{"affiliates", url.Values{"limit": {"0"}}, func(s *users.OAService) (*users.OAResponse, error) {
			return s.ListAffiliates(&zero)
		}},
		{"vendors", nil, (*users.OAService).ListVendors},
		{"vendors/active", nil, (*users.OAService).ListActiveVendors},
		{"participants/non-active", nil, (*users.OAService).ListInactiveParticipants},
		{"participants/plain", nil, func(s *users.OAService) (*users.OAResponse, error) {
			return s.ListPlainParticipants(nil)
		}},
		{"participants/plain", nil, func(s *users.OAService) (*users.OAResponse, error) {
			return s.ListPlainParticipants(&users.OAPage{})
		}},
		{"participants/plain", url.Values{"offset": {"0"}}, func(s *users.OAService) (*users.OAResponse, error) {
			return s.ListPlainParticipants(&users.OAPage{Offset: &zero})
		}},
		{"participants/plain", url.Values{"limit": {"9007199254740993"}}, func(s *users.OAService) (*users.OAResponse, error) {
			return s.ListPlainParticipants(&users.OAPage{Limit: &limit})
		}},
		{"participants/plain", url.Values{"offset": {"0"}, "limit": {"9007199254740993"}}, func(s *users.OAService) (*users.OAResponse, error) {
			return s.ListPlainParticipants(&users.OAPage{Offset: &zero, Limit: &limit})
		}},
		{"telematics-connections", nil, func(s *users.OAService) (*users.OAResponse, error) {
			return s.ListTelematicsConnections(nil)
		}},
		{"telematics-connections", nil, func(s *users.OAService) (*users.OAResponse, error) {
			return s.ListTelematicsConnections(&users.OAPage{})
		}},
		{"telematics-connections", url.Values{"offset": {"0"}}, func(s *users.OAService) (*users.OAResponse, error) {
			return s.ListTelematicsConnections(&users.OAPage{Offset: &zero})
		}},
		{"telematics-connections", url.Values{"limit": {"9007199254740993"}}, func(s *users.OAService) (*users.OAResponse, error) {
			return s.ListTelematicsConnections(&users.OAPage{Limit: &limit})
		}},
		{"telematics-connections", url.Values{"offset": {"0"}, "limit": {"9007199254740993"}}, func(s *users.OAService) (*users.OAResponse, error) {
			return s.ListTelematicsConnections(&users.OAPage{Offset: &zero, Limit: &limit})
		}},
	} {
		for _, code := range []int{200, 307, 422} {
			service, calls, body := oaListFixture(tc.path, tc.query, code)
			result, err := tc.call(service)
			if result == nil || result.StatusCode != code || string(result.Body) != oaListBody || *calls != 1 || !body.closed ||
				(code == 200 && err != nil) || (code != 200 && !errors.Is(err, route4me.InvalidStatusCode)) {
				t.Fatalf("%s: unexpected result for HTTP %d", tc.path, code)
			}
		}
		service, calls, _ := oaListFixture(tc.path, tc.query, 200)
		service.Client.APIKey = ""
		if result, err := tc.call(service); result != nil || err == nil || *calls != 0 {
			t.Fatalf("%s: missing credential reached transport", tc.path)
		}
	}
}

func printOAListLength(result *users.OAResponse, err error) {
	if err != nil {
		fmt.Println(err)
		return
	}
	var response struct {
		Data []json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(result.Body, &response); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(len(response.Data))
}

func ExampleOAService_ListAdmins() {
	service, _, _ := oaListFixture("admins", nil, 200)
	printOAListLength(service.ListAdmins())
	// Output: 1
}

func ExampleOAService_ListActiveAdmins() {
	service, _, _ := oaListFixture("admins/active", nil, 200)
	printOAListLength(service.ListActiveAdmins())
	// Output: 1
}

func ExampleOAService_ListActiveAffiliates() {
	service, _, _ := oaListFixture("affiliates/active", nil, 200)
	printOAListLength(service.ListActiveAffiliates())
	// Output: 1
}

func ExampleOAService_ListAffiliates() {
	limit := int64(25)
	service, _, _ := oaListFixture("affiliates", url.Values{"limit": {"25"}}, 200)
	printOAListLength(service.ListAffiliates(&limit))
	// Output: 1
}

func ExampleOAService_ListVendors() {
	service, _, _ := oaListFixture("vendors", nil, 200)
	printOAListLength(service.ListVendors())
	// Output: 1
}

func ExampleOAService_ListActiveVendors() {
	service, _, _ := oaListFixture("vendors/active", nil, 200)
	printOAListLength(service.ListActiveVendors())
	// Output: 1
}

func ExampleOAService_ListInactiveParticipants() {
	service, _, _ := oaListFixture("participants/non-active", nil, 200)
	printOAListLength(service.ListInactiveParticipants())
	// Output: 1
}

func ExampleOAService_ListPlainParticipants() {
	limit := int64(25)
	service, _, _ := oaListFixture("participants/plain", url.Values{"limit": {"25"}}, 200)
	printOAListLength(service.ListPlainParticipants(&users.OAPage{Limit: &limit}))
	// Output: 1
}

func ExampleOAService_ListTelematicsConnections() {
	limit := int64(25)
	service, _, _ := oaListFixture("telematics-connections", url.Values{"limit": {"25"}}, 200)
	printOAListLength(service.ListTelematicsConnections(&users.OAPage{Limit: &limit}))
	// Output: 1
}
