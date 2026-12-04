package users_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/users"
)

const reportPath = "/api/v1/report/settings"

func reportFixture(method, id, payload, result string, status int) (*users.OAService, *int, *appLicenseBody) {
	service := users.NewOAService("example key+")
	calls := 0
	body := &appLicenseBody{Reader: strings.NewReader(result)}
	service.Client.Client.Transport = userReadTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		query := url.Values{"api_key": {"example key+"}}
		if method != http.MethodPost {
			query.Set("user_id", id)
		}
		if calls != 1 || r.Method != method || r.URL.Scheme != "https" || r.URL.Host != "oa.route4me.com" || r.URL.Path != reportPath ||
			r.URL.RawQuery != query.Encode() || r.Header.Get("Accept") != "application/json" {
			return nil, errors.New("unexpected report settings request")
		}
		if method == http.MethodPost {
			if r.Body == nil || r.Header.Get("Content-Type") != "application/json" {
				return nil, errors.New("missing report settings JSON")
			}
			defer r.Body.Close()
			data, err := io.ReadAll(r.Body)
			if err != nil || string(data) != payload {
				return nil, errors.New("report request body changed")
			}
		} else if r.Body != nil || r.Header.Get("Content-Type") != "" {
			return nil, errors.New("unexpected body or content type")
		}
		return &http.Response{StatusCode: status, Header: http.Header{"Location": {"https://example.invalid/unused"}}, Body: body, Request: r}, nil
	})
	return service, &calls, body
}

func TestOAAccountReportSettings(t *testing.T) {
	id, empty := "local-user", ""
	const values = `{"stop_cost":0,"member_id":9007199254740993,"operating_cost_mile":0.1234567890123456789,"future":null}`
	for _, tc := range []struct {
		params users.OAReportSettingsParams
		body   string
	}{
		{users.OAReportSettingsParams{}, `{}`},
		{users.OAReportSettingsParams{Settings: json.RawMessage(`{}`)}, `{"settings":{}}`},
		{users.OAReportSettingsParams{UserID: &id, Description: &empty, Settings: json.RawMessage(values)}, `{"user_id":"local-user","description":"","settings":` + values + `}`},
	} {
		service, calls, body := reportFixture("POST", "", tc.body, `{"settings_id":"example","extra":1}`, 201)
		result, err := service.CreateReportSettings(&tc.params)
		if err != nil || result == nil || result.StatusCode != 201 || string(result.Body) != `{"settings_id":"example","extra":1}` || *calls != 1 || !body.closed {
			t.Fatalf("unexpected create result: %v", err)
		}
	}
	for _, method := range []string{"GET", "DELETE"} {
		for _, status := range []int{200, 204, 307, 404} {
			const userID = "member/? #+% 雪"
			payload := `{"message":"sample","extra":9007199254740993}`
			if status == 204 {
				payload = ""
			}
			service, calls, body := reportFixture(method, userID, "", payload, status)
			call := service.GetReportSettings
			if method == "DELETE" {
				call = service.DeleteReportSettings
			}
			result, err := call(userID)
			if result == nil || result.StatusCode != status || string(result.Body) != payload || *calls != 1 || !body.closed ||
				(status < 300 && err != nil) || (status >= 300 && !errors.Is(err, route4me.InvalidStatusCode)) {
				t.Fatalf("%s status %d: response or error changed", method, status)
			}
		}
	}
}

func TestOAAccountReportSettingsValidation(t *testing.T) {
	service, calls, _ := reportFixture("GET", "", "", "", 200)
	for _, params := range []*users.OAReportSettingsParams{nil, {Settings: json.RawMessage("")}, {Settings: json.RawMessage("null")}, {Settings: json.RawMessage("[]")}, {Settings: json.RawMessage("{")}} {
		if result, err := service.CreateReportSettings(params); result != nil || err == nil {
			t.Fatal("invalid create reached transport")
		}
	}
	for _, method := range []func(string) (*users.OAResponse, error){service.GetReportSettings, service.DeleteReportSettings} {
		if result, err := method(""); result != nil || err == nil {
			t.Fatal("accepted missing report user ID")
		}
	}
	service.Client.APIKey = ""
	_, createErr := service.CreateReportSettings(&users.OAReportSettingsParams{})
	_, getErr := service.GetReportSettings("sample")
	_, deleteErr := service.DeleteReportSettings("sample")
	if *calls != 0 || createErr == nil || getErr == nil || deleteErr == nil {
		t.Fatal("invalid report input reached transport")
	}
}

func ExampleOAService_CreateReportSettings() {
	id := "example-user"
	service, _, _ := reportFixture("POST", "", `{"user_id":"example-user","settings":{"stop_cost":0}}`, `{"settings_id":"example-id"}`, 201)
	result, err := service.CreateReportSettings(&users.OAReportSettingsParams{UserID: &id, Settings: json.RawMessage(`{"stop_cost":0}`)})
	if err == nil {
		fmt.Println(string(result.Body))
	}
	// Output: {"settings_id":"example-id"}
}

func ExampleOAService_GetReportSettings() {
	service, _, _ := reportFixture("GET", "example-user", "", `{"settings":{"stop_cost":0}}`, 200)
	result, err := service.GetReportSettings("example-user")
	if err == nil {
		fmt.Println(string(result.Body))
	}
	// Output: {"settings":{"stop_cost":0}}
}

func ExampleOAService_DeleteReportSettings() {
	service, _, _ := reportFixture("DELETE", "example-user", "", `{"message":"deleted"}`, 200)
	result, err := service.DeleteReportSettings("example-user")
	if err == nil {
		fmt.Println(string(result.Body))
	}
	// Output: {"message":"deleted"}
}
