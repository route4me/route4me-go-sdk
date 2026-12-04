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

type oaFixture struct {
	baseURL      *url.URL
	method, path string
	payload      string
	query        url.Values
	authToken    string
	status       int
	headers      http.Header
	body         *appLicenseBody
	transportErr error
	calls        int
}

// No fixture delegates to another transport or opens a network connection.
func (fixture *oaFixture) RoundTrip(request *http.Request) (*http.Response, error) {
	fixture.calls++
	if fixture.calls != 1 || request.Method != fixture.method || request.URL.Scheme != fixture.baseURL.Scheme ||
		request.URL.Host != fixture.baseURL.Host || request.URL.EscapedPath() != fixture.baseURL.EscapedPath()+fixture.path ||
		!reflect.DeepEqual(request.URL.Query(), fixture.query) || request.Header.Get("X-Auth-Token") != fixture.authToken ||
		request.Header.Get("Content-Type") != "application/json" || request.Header.Get("Accept") != "application/json" || request.Body == nil {
		return nil, errors.New("unexpected OA request")
	}
	wantHeaders := 2
	if fixture.authToken != "" {
		wantHeaders++
	}
	if len(request.Header) != wantHeaders {
		return nil, errors.New("unexpected OA header")
	}
	defer request.Body.Close()
	body, err := io.ReadAll(request.Body)
	if err != nil || request.ContentLength != int64(len(body)) {
		return nil, errors.New("unexpected OA body length")
	}
	got, err := teamWriteJSON(strings.NewReader(string(body)))
	if err != nil {
		return nil, err
	}
	want, err := teamWriteJSON(strings.NewReader(fixture.payload))
	if err != nil || !reflect.DeepEqual(got, want) {
		return nil, errors.New("unexpected OA fields or JSON types")
	}
	if fixture.transportErr != nil {
		return nil, fixture.transportErr
	}
	return &http.Response{StatusCode: fixture.status, Header: fixture.headers, Body: fixture.body, Request: request}, nil
}

func newOAFixture(method, path, payload, response string) (*users.OAService, *oaFixture) {
	baseURL, err := url.Parse("https://example.invalid/custom")
	if err != nil {
		panic(err)
	}
	fixture := &oaFixture{
		baseURL: baseURL, method: method, path: path, payload: payload, status: http.StatusOK,
		query:   url.Values{"api_key": {"synthetic +&?=key"}},
		headers: http.Header{"Content-Type": {"application/json"}}, body: &appLicenseBody{Reader: strings.NewReader(response)},
	}
	service := users.NewOAServiceWithOptions("synthetic +&?=key", 9*time.Second, baseURL.String())
	service.Client.Client.Transport = fixture
	return service, fixture
}

func TestOAAccountRequests(t *testing.T) {
	text, empty, flag := "synthetic +&?=\"雪", "", false
	id, zero := int64(9007199254740993), int64(0)
	fields := users.OAUserParams{CompanyName: &empty, FirstName: &text, LastName: &empty, Password: &text, Website: &empty, Email: &text, PhoneNumber: &empty}
	participant := users.OAParticipantParams{OAUserParams: fields, AffiliateUserID: &text, OriginR4MMemberID: &id}
	vendor := users.OAVendorParams{OAUserParams: fields, VendorID: &id}
	connection := users.OATelematicsConnectionParams{ParticipantUserID: &text, Name: &empty, VendorID: &id, ValidateRemoteCredentials: &flag, APIKey: &text, VehiclePositionRefreshRate: &zero}
	const common = `"company_name":"","first_name":"synthetic +&?=\"雪","last_name":"","password":"synthetic +&?=\"雪","website":"","email":"synthetic +&?=\"雪","phone_number":""`
	cases := []struct {
		name, method, path, payload string
		token                       bool
		call                        func(*users.OAService) (*users.OAResponse, error)
	}{
		{"admin", "POST", "/api/v1/user/admins", `{` + common + `}`, false, func(s *users.OAService) (*users.OAResponse, error) { return s.CreateAdmin(&fields) }},
		{"participant", "POST", "/api/v1/user/participants", `{` + common + `,"affiliate_user_id":"synthetic +&?=\"雪","origin_r4m_member_id":9007199254740993}`, false, func(s *users.OAService) (*users.OAResponse, error) { return s.CreateParticipant(&participant) }},
		{"vendor", "POST", "/api/v1/user/vendors", `{` + common + `,"vendor_id":9007199254740993}`, false, func(s *users.OAService) (*users.OAResponse, error) { return s.CreateVendor(&vendor) }},
		{"connection", "POST", "/api/v1/user/participants/path%2Fid%3F%23%25/telematics-connection", `{"participant_user_id":"synthetic +&?=\"雪","name":"","vendor_id":9007199254740993,"validate_remote_credentials":false,"api_key":"synthetic +&?=\"雪","vehicle_position_refresh_rate":0}`, false, func(s *users.OAService) (*users.OAResponse, error) {
			return s.CreateParticipantConnection("path/id?#%", &connection)
		}},
		{"key", "POST", "/api/v1/api_keys", `{"user_id":"synthetic +&?=\"雪"}`, true, func(s *users.OAService) (*users.OAResponse, error) {
			return s.CreateAPIKey("synthetic-token", &users.OAAPIKeyParams{UserID: &text})
		}},
		{"admin-inactive", "PATCH", "/api/v1/user/admins/path%2Fid%3F%23%25", `{"is_active":false}`, false, func(s *users.OAService) (*users.OAResponse, error) { return s.SetAdminActive("path/id?#%", false) }},
		{"affiliate-inactive", "PATCH", "/api/v1/user/affiliates/path%2Fid%3F%23%25", `{"is_active":false}`, false, func(s *users.OAService) (*users.OAResponse, error) { return s.SetAffiliateActive("path/id?#%", false) }},
		{"participant-inactive", "PATCH", "/api/v1/user/participants/path%2Fid%3F%23%25", `{"is_active":false}`, false, func(s *users.OAService) (*users.OAResponse, error) {
			return s.SetParticipantActive("path/id?#%", false)
		}},
		{"admin-active", "PATCH", "/api/v1/user/admins/user", `{"is_active":true}`, false, func(s *users.OAService) (*users.OAResponse, error) { return s.SetAdminActive("user", true) }},
		{"affiliate-active", "PATCH", "/api/v1/user/affiliates/user", `{"is_active":true}`, false, func(s *users.OAService) (*users.OAResponse, error) { return s.SetAffiliateActive("user", true) }},
		{"participant-active", "PATCH", "/api/v1/user/participants/user", `{"is_active":true}`, false, func(s *users.OAService) (*users.OAResponse, error) { return s.SetParticipantActive("user", true) }},
		{"omitted-admin", "POST", "/api/v1/user/admins", `{}`, false, func(s *users.OAService) (*users.OAResponse, error) { return s.CreateAdmin(&users.OAUserParams{}) }},
		{"omitted-participant", "POST", "/api/v1/user/participants", `{}`, false, func(s *users.OAService) (*users.OAResponse, error) {
			return s.CreateParticipant(&users.OAParticipantParams{})
		}},
		{"omitted-vendor", "POST", "/api/v1/user/vendors", `{}`, false, func(s *users.OAService) (*users.OAResponse, error) { return s.CreateVendor(&users.OAVendorParams{}) }},
		{"omitted-connection", "POST", "/api/v1/user/participants/user/telematics-connection", `{}`, false, func(s *users.OAService) (*users.OAResponse, error) {
			return s.CreateParticipantConnection("user", &users.OATelematicsConnectionParams{})
		}},
		{"omitted-key", "POST", "/api/v1/api_keys", `{}`, true, func(s *users.OAService) (*users.OAResponse, error) {
			return s.CreateAPIKey("synthetic-token", &users.OAAPIKeyParams{})
		}},
	}
	before, err := json.Marshal([]interface{}{fields, participant, vendor, connection})
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			service, fixture := newOAFixture(test.method, test.path, test.payload, `{"data":{"user_id":"synthetic-user"},"metadata":{"id":9007199254740993}}`)
			if test.token {
				fixture.query, fixture.authToken = url.Values{}, "synthetic-token"
			}
			client, httpClient := service.Client, service.Client.Client
			result, err := test.call(service)
			if err != nil || result == nil || result.StatusCode != 200 || !strings.Contains(string(result.Body), "9007199254740993") || fixture.calls != 1 || !fixture.body.closed {
				t.Fatal("OA request or response mismatch")
			}
			if service.Client != client || client.Client != httpClient || httpClient.Transport != fixture || httpClient.Timeout != 9*time.Second || client.BaseURL != fixture.baseURL.String() || client.APIKey != "synthetic +&?=key" {
				t.Fatal("configured OA client changed")
			}
		})
	}
	after, err := json.Marshal([]interface{}{fields, participant, vendor, connection})
	if err != nil || string(before) != string(after) {
		t.Fatal("OA inputs were modified")
	}
	service := users.NewOAService("synthetic")
	if service.Client.BaseURL != users.OABaseURL || service.Client.APIKey != "synthetic" || service.Client.Client.Timeout != route4me.DefaultTimeout {
		t.Fatal("OA defaults changed")
	}
}

func TestOAAccountInvalidInput(t *testing.T) {
	calls := []func(*users.OAService) (*users.OAResponse, error){
		func(s *users.OAService) (*users.OAResponse, error) { return s.CreateAdmin(nil) },
		func(s *users.OAService) (*users.OAResponse, error) { return s.CreateParticipant(nil) },
		func(s *users.OAService) (*users.OAResponse, error) { return s.CreateVendor(nil) },
		func(s *users.OAService) (*users.OAResponse, error) { return s.CreateParticipantConnection("id", nil) },
		func(s *users.OAService) (*users.OAResponse, error) {
			return s.CreateParticipantConnection("", &users.OATelematicsConnectionParams{})
		},
		func(s *users.OAService) (*users.OAResponse, error) { return s.CreateAPIKey("token", nil) },
		func(s *users.OAService) (*users.OAResponse, error) {
			return s.CreateAPIKey("", &users.OAAPIKeyParams{})
		},
		func(s *users.OAService) (*users.OAResponse, error) { return s.SetAdminActive("", false) },
		func(s *users.OAService) (*users.OAResponse, error) { return s.SetAffiliateActive("", false) },
		func(s *users.OAService) (*users.OAResponse, error) { return s.SetParticipantActive("", false) },
		func(s *users.OAService) (*users.OAResponse, error) { return s.SetAdminActive(".", false) },
		func(s *users.OAService) (*users.OAResponse, error) { return s.SetAffiliateActive("..", false) },
		func(s *users.OAService) (*users.OAResponse, error) {
			return s.CreateParticipantConnection("..", &users.OATelematicsConnectionParams{})
		},
		func(s *users.OAService) (*users.OAResponse, error) {
			s.Client.APIKey = ""
			return s.CreateAdmin(&users.OAUserParams{})
		},
	}
	for _, call := range calls {
		service, fixture := newOAFixture("POST", "/unused", `{}`, "")
		if result, err := call(service); result != nil || err == nil || fixture.calls != 0 {
			t.Fatal("invalid input reached OA transport")
		}
	}
}

func TestOAAccountResponsesAndErrors(t *testing.T) {
	for _, status := range []int{200, 201, 202, 204, 299, 300, 401, 422, 500} {
		for _, body := range []string{"", `{"data":{"id":9007199254740993,"private":"synthetic"},"metadata":null}`, "not JSON\n", "\x00\xff"} {
			service, fixture := newOAFixture("POST", "/api/v1/user/admins", `{}`, body)
			fixture.status = status
			result, err := service.CreateAdmin(&users.OAUserParams{})
			wantErr := status >= 300
			if (err != nil) != wantErr || (wantErr && !errors.Is(err, route4me.InvalidStatusCode)) || result == nil || result.StatusCode != status || string(result.Body) != body || fixture.calls != 1 || !fixture.body.closed {
				t.Fatal("OA raw response or HTTP error mismatch")
			}
			result.Header.Set("Content-Type", "changed")
			if fixture.headers.Get("Content-Type") != "application/json" {
				t.Fatal("OA response headers alias the transport")
			}
		}
	}
	for _, status := range []int{200, 500} {
		service, fixture := newOAFixture("POST", "/api/v1/user/admins", `{}`, "")
		fixture.status = status
		fixture.body.Reader = io.MultiReader(strings.NewReader("partial"), appLicenseReadError{})
		result, err := service.CreateAdmin(&users.OAUserParams{})
		if !errors.Is(err, io.ErrUnexpectedEOF) || result == nil || result.StatusCode != status || string(result.Body) != "partial" || !fixture.body.closed {
			t.Fatal("OA read failure lost bytes or closure")
		}
	}
	service, fixture := newOAFixture("POST", "/api/v1/user/admins", `{}`, "")
	cause := errors.New("synthetic private transport detail")
	fixture.transportErr = cause
	if result, err := service.CreateAdmin(&users.OAUserParams{}); result != nil || !errors.Is(err, cause) || strings.Contains(err.Error(), "synthetic") || fixture.calls != 1 {
		t.Fatal("OA transport error lost cause or exposed details")
	}
}

func TestOAAccountRedirect(t *testing.T) {
	for _, tokenAuth := range []bool{false, true} {
		service, fixture := newOAFixture("POST", "/api/v1/user/admins", `{}`, "redirect reply")
		fixture.status = http.StatusTemporaryRedirect
		fixture.headers.Set("Location", "https://elsewhere.invalid/replay")
		redirectCalls := 0
		original := errors.New("original redirect policy")
		service.Client.Client.CheckRedirect = func(*http.Request, []*http.Request) error {
			redirectCalls++
			return original
		}
		var result *users.OAResponse
		var err error
		if tokenAuth {
			fixture.path, fixture.query, fixture.authToken = "/api/v1/api_keys", url.Values{}, "synthetic-token"
			result, err = service.CreateAPIKey("synthetic-token", &users.OAAPIKeyParams{})
		} else {
			result, err = service.CreateAdmin(&users.OAUserParams{})
		}
		if !errors.Is(err, route4me.InvalidStatusCode) || result == nil || result.StatusCode != 307 || string(result.Body) != "redirect reply" || fixture.calls != 1 || redirectCalls != 0 || !fixture.body.closed {
			t.Fatal("OA write followed a redirect")
		}
		if service.Client.Client.CheckRedirect(nil, nil) != original || redirectCalls != 1 {
			t.Fatal("caller redirect policy changed")
		}
	}
}

func ExampleOAService_CreateAPIKey() {
	// Use an existing auth token. The fixture never creates a real key.
	service, fixture := newOAFixture("POST", "/api/v1/api_keys", `{"user_id":"synthetic-user"}`, `{"data":{"api_key_id":"synthetic-key-id","public":"synthetic-public","private":"synthetic-private"}}`)
	fixture.query, fixture.authToken = url.Values{}, "synthetic-token"
	userID := "synthetic-user"
	result, err := service.CreateAPIKey("synthetic-token", &users.OAAPIKeyParams{UserID: &userID})
	if err != nil {
		fmt.Println(err)
		return
	}
	var response struct {
		Data struct {
			ID string `json:"api_key_id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(result.Body, &response); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(response.Data.ID) // Do not print returned public/private credentials.
	// Output: synthetic-key-id
}

func printOAUser(result *users.OAResponse, err error) {
	if err != nil {
		fmt.Println(err)
		return
	}
	var response struct {
		Data struct {
			UserID string `json:"user_id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(result.Body, &response); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(response.Data.UserID)
}

func ExampleOAService_CreateAdmin() {
	service, _ := newOAFixture("POST", "/api/v1/user/admins", `{"first_name":"Example","email":"admin@example.invalid"}`, `{"data":{"user_id":"synthetic-admin"}}`)
	name, email := "Example", "admin@example.invalid"
	printOAUser(service.CreateAdmin(&users.OAUserParams{FirstName: &name, Email: &email}))
	// Output: synthetic-admin
}

func ExampleOAService_CreateParticipant() {
	service, _ := newOAFixture("POST", "/api/v1/user/participants", `{"affiliate_user_id":"synthetic-affiliate","origin_r4m_member_id":9007199254740993}`, `{"data":{"user_id":"synthetic-participant"}}`)
	affiliate, memberID := "synthetic-affiliate", int64(9007199254740993)
	printOAUser(service.CreateParticipant(&users.OAParticipantParams{AffiliateUserID: &affiliate, OriginR4MMemberID: &memberID}))
	// Output: synthetic-participant
}

func ExampleOAService_CreateVendor() {
	service, _ := newOAFixture("POST", "/api/v1/user/vendors", `{"email":"vendor@example.invalid","vendor_id":17}`, `{"data":{"user_id":"synthetic-vendor-user"}}`)
	email, vendorID := "vendor@example.invalid", int64(17)
	printOAUser(service.CreateVendor(&users.OAVendorParams{OAUserParams: users.OAUserParams{Email: &email}, VendorID: &vendorID}))
	// Output: synthetic-vendor-user
}

func ExampleOAService_CreateParticipantConnection() {
	// Synthetic credentials and explicit false keep this example self-contained.
	service, _ := newOAFixture("POST", "/api/v1/user/participants/synthetic-user/telematics-connection", `{"participant_user_id":"synthetic-user","name":"Example","vendor_id":17,"validate_remote_credentials":false,"api_key":"synthetic-provider-key"}`, `{"data":{"telematics_connection_id":"synthetic-connection"},"metadata":{"user_id":"synthetic-user"}}`)
	userID, name, key, vendorID, validate := "synthetic-user", "Example", "synthetic-provider-key", int64(17), false
	result, err := service.CreateParticipantConnection(userID, &users.OATelematicsConnectionParams{ParticipantUserID: &userID, Name: &name, VendorID: &vendorID, ValidateRemoteCredentials: &validate, APIKey: &key})
	if err != nil {
		fmt.Println(err)
		return
	}
	var response struct {
		Data struct {
			ID string `json:"telematics_connection_id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(result.Body, &response); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(response.Data.ID)
	// Output: synthetic-connection
}

func ExampleOAService_SetAdminActive() {
	service, _ := newOAFixture("PATCH", "/api/v1/user/admins/synthetic-admin", `{"is_active":false}`, `{"data":{"user_id":"synthetic-admin"}}`)
	printOAUser(service.SetAdminActive("synthetic-admin", false))
	// Output: synthetic-admin
}

func ExampleOAService_SetAffiliateActive() {
	service, _ := newOAFixture("PATCH", "/api/v1/user/affiliates/synthetic-affiliate", `{"is_active":false}`, `{"data":{"user_id":"synthetic-affiliate"}}`)
	printOAUser(service.SetAffiliateActive("synthetic-affiliate", false))
	// Output: synthetic-affiliate
}

func ExampleOAService_SetParticipantActive() {
	service, _ := newOAFixture("PATCH", "/api/v1/user/participants/synthetic-participant", `{"is_active":false}`, `{"data":{"user_id":"synthetic-participant"}}`)
	printOAUser(service.SetParticipantActive("synthetic-participant", false))
	// Output: synthetic-participant
}
