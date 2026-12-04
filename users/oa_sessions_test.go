package users_test

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/users"
)

func oaSessionRead(path, query, token, cookie, payload string, status int) (*users.OAService, *int, *appLicenseBody) {
	service := users.NewOAServiceWithOptions("unused-service-key", 0, "https://example.invalid/base")
	body := &appLicenseBody{Reader: strings.NewReader(payload)}
	calls := 0
	service.Client.Client.Transport = userReadTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if calls != 1 || r.Method != http.MethodGet || r.URL.Host != "example.invalid" || r.URL.EscapedPath() != "/base"+path ||
			r.URL.RawQuery != query || r.Header.Get("X-Auth-Token") != token || r.Header.Get("Accept") != "application/json" ||
			r.Header.Get("Content-Type") != "" || r.Header.Get("Cookie") != cookie || r.Body != nil {
			return nil, errors.New("unexpected OA session read")
		}
		return &http.Response{StatusCode: status, Header: http.Header{"Location": {"https://unused.invalid/"}}, Body: body, Request: r}, nil
	})
	return service, &calls, body
}

func TestOAAccountSessions(t *testing.T) {
	zero, limit := int64(0), int64(9007199254740993)
	for _, status := range []int{200, 307, 401} {
		const loginBody = `{"token":"synthetic-response"}`
		service, fixture := newOAFixture("POST", "/api/v1/user/login", `{"email":"someone@example.invalid","password":"synthetic-only"}`, loginBody)
		fixture.query, fixture.status = url.Values{}, status
		fixture.headers.Set("Location", "https://unused.invalid/")
		result, err := service.Login("someone@example.invalid", "synthetic-only")
		checkOASessionResult(t, result, err, status, loginBody, fixture.calls, fixture.body)

		const logoutBody = `{"status":"ok"}`
		service, calls, body := oaSessionRead("/api/v1/user/logout", "", "", "session=sample", logoutBody, status)
		jar, err := cookiejar.New(nil)
		if err != nil {
			t.Fatal(err)
		}
		origin, _ := url.Parse("https://example.invalid")
		jar.SetCookies(origin, []*http.Cookie{{Name: "session", Value: "sample", Path: "/"}})
		service.Client.Client.Jar = jar
		result, err = service.Logout()
		checkOASessionResult(t, result, err, status, logoutBody, *calls, body)

		for _, tc := range []struct {
			page  *users.OAPage
			query string
		}{{nil, ""}, {&users.OAPage{Offset: &zero, Limit: &limit}, "limit=9007199254740993&offset=0"}} {
			service, calls, body = oaSessionRead("/api/v1/api_keys", tc.query, "synthetic-header", "", oaListBody, status)
			result, err = service.ListAPIKeys("synthetic-header", tc.page)
			checkOASessionResult(t, result, err, status, oaListBody, *calls, body)
		}
	}
	service, calls, _ := oaSessionRead("/unused", "", "", "", "{}", 200)
	if result, err := service.ListAPIKeys("", nil); err == nil || result != nil || *calls != 0 {
		t.Fatal("empty OA auth token reached transport")
	}
}

func checkOASessionResult(t *testing.T, result *users.OAResponse, err error, code int, payload string, calls int, body *appLicenseBody) {
	t.Helper()
	if result == nil || result.StatusCode != code || string(result.Body) != payload || calls != 1 || !body.closed ||
		(code == 200 && err != nil) || (code != 200 && !errors.Is(err, route4me.InvalidStatusCode)) {
		t.Fatalf("unexpected OA result for HTTP %d", code)
	}
}

const oaDrawBody = `{"data":[],"draw":1,"recordsTotal":0,"recordsFiltered":0}`

func oaDrawFixture(path string, want map[string]string, code int) (*users.OAService, *int, *appLicenseBody) {
	service := users.NewOAServiceWithOptions("synthetic &key", 0, "https://example.invalid/base")
	body := &appLicenseBody{Reader: strings.NewReader(oaDrawBody)}
	calls := 0
	service.Client.Client.Transport = userReadTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if calls != 1 || r.Method != http.MethodPost || r.URL.Host != "example.invalid" || r.URL.EscapedPath() != "/base"+path ||
			r.URL.RawQuery != "api_key=synthetic+%26key" || r.Header.Get("Accept") != "application/json" || r.Header.Get("X-Auth-Token") != "" || r.Body == nil {
			return nil, errors.New("unexpected OA draw request")
		}
		defer r.Body.Close()
		reader, err := r.MultipartReader()
		if err != nil {
			return nil, err
		}
		got := map[string]string{}
		for {
			part, err := reader.NextPart()
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, err
			}
			value, err := io.ReadAll(part)
			if err != nil {
				return nil, err
			}
			if _, duplicate := got[part.FormName()]; duplicate || part.FileName() != "" {
				return nil, errors.New("unexpected OA draw part")
			}
			got[part.FormName()] = string(value)
		}
		if !reflect.DeepEqual(got, want) {
			return nil, errors.New("unexpected OA draw fields")
		}
		return &http.Response{StatusCode: code, Header: http.Header{"Location": {"https://unused.invalid/"}}, Body: body, Request: r}, nil
	})
	return service, &calls, body
}

func TestOAAccountDraws(t *testing.T) {
	for _, op := range []struct {
		path string
		call func(*users.OAService, users.OADraw) (*users.OAResponse, error)
	}{
		{"/api/v1/user/participants/plain", (*users.OAService).DrawPlainParticipants},
		{"/api/v1/user/telematics-connections", (*users.OAService).DrawTelematicsConnections},
	} {
		for _, status := range []int{200, 307, 422} {
			service, calls, body := oaDrawFixture(op.path, map[string]string{"draw": "9007199254740993", "start": "0", "length": "-1"}, status)
			result, err := op.call(service, users.OADraw{Draw: 9007199254740993, Start: 0, Length: -1})
			checkOASessionResult(t, result, err, status, oaDrawBody, *calls, body)
		}
		service, calls, _ := oaDrawFixture(op.path, nil, 200)
		service.Client.APIKey = ""
		if result, err := op.call(service, users.OADraw{}); err == nil || result != nil || *calls != 0 {
			t.Fatal("missing OA key reached transport")
		}
	}
}

func ExampleOAService_Login() {
	service, fixture := newOAFixture("POST", "/api/v1/user/login", `{"email":"member@example.invalid","password":"synthetic-only"}`, `{"token":"example"}`)
	fixture.query = url.Values{}
	result, err := service.Login("member@example.invalid", "synthetic-only")
	if err == nil {
		fmt.Println(result.StatusCode)
	}
	// Output: 200
}

func ExampleOAService_Logout() {
	service, _, _ := oaSessionRead("/api/v1/user/logout", "", "", "", `{"status":"ok"}`, 200)
	result, err := service.Logout()
	if err == nil {
		fmt.Println(result.StatusCode)
	}
	// Output: 200
}

func ExampleOAService_ListAPIKeys() {
	service, _, _ := oaSessionRead("/api/v1/api_keys", "", "example", "", oaListBody, 200)
	printOAListLength(service.ListAPIKeys("example", nil))
	// Output: 1
}

func ExampleOAService_DrawPlainParticipants() {
	service, _, _ := oaDrawFixture("/api/v1/user/participants/plain", map[string]string{"draw": "1", "start": "0", "length": "20"}, 200)
	printOAListLength(service.DrawPlainParticipants(users.OADraw{Draw: 1, Length: 20}))
	// Output: 0
}

func ExampleOAService_DrawTelematicsConnections() {
	service, _, _ := oaDrawFixture("/api/v1/user/telematics-connections", map[string]string{"draw": "1", "start": "0", "length": "20"}, 200)
	printOAListLength(service.DrawTelematicsConnections(users.OADraw{Draw: 1, Length: 20}))
	// Output: 0
}
