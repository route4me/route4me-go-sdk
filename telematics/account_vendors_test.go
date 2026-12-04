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
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/telematics"
)

type accountVendorFixture struct {
	baseURL        *url.URL
	token          string
	status         int
	body           *connectionObservedBody
	transportError error
	calls          int
}

// The fixture never delegates to a network or makes authentication requests.
func (fixture *accountVendorFixture) RoundTrip(request *http.Request) (*http.Response, error) {
	fixture.calls++
	if fixture.calls != 1 || request.Method != http.MethodGet || request.URL.Scheme != fixture.baseURL.Scheme ||
		request.URL.Host != fixture.baseURL.Host || request.URL.EscapedPath() != fixture.baseURL.EscapedPath()+"/api.v4/telematics/vendors.php" ||
		!reflect.DeepEqual(request.URL.Query(), url.Values{"api_token": {fixture.token}}) || request.Body != nil ||
		request.ContentLength != 0 || request.Header.Get("Content-Type") != "" || request.Header.Get("Authorization") != "" || request.Header.Get("Accept") != "" {
		return nil, errors.New("unexpected account vendor request")
	}
	if fixture.transportError != nil {
		return nil, fixture.transportError
	}
	return &http.Response{StatusCode: fixture.status, Body: fixture.body, Request: request}, nil
}

func newAccountVendorFixture(response string) (*telematics.ConnectionService, *accountVendorFixture) {
	baseURL, err := url.Parse("https://example.invalid/custom")
	if err != nil {
		panic(err)
	}
	fixture := &accountVendorFixture{
		baseURL: baseURL, token: "synthetic token +&?=雪", status: http.StatusOK,
		body: &connectionObservedBody{reader: strings.NewReader(response)},
	}
	service := telematics.NewConnectionServiceWithOptions("unused-synthetic-key", 11*time.Second, baseURL.String())
	service.Client.Client.Transport = fixture
	return service, fixture
}

func TestConnectionServiceVendorInfoRequest(t *testing.T) {
	for _, baseURL := range []string{telematics.ConnectionBaseURL, "https://example.invalid/custom"} {
		service, fixture := newAccountVendorFixture(`[]`)
		var err error
		fixture.baseURL, err = url.Parse(baseURL)
		if err != nil {
			t.Fatal("invalid test base URL")
		}
		service.Client.BaseURL = baseURL
		client, httpClient := service.Client, service.Client.Client
		redirectError := errors.New("synthetic redirect policy")
		httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return redirectError }
		vendors, err := service.GetVendorsInfo(fixture.token)
		if err != nil || vendors == nil || len(vendors) != 0 || fixture.calls != 1 || !fixture.body.closed {
			t.Fatal("account vendor list request failed")
		}
		if service.Client != client || client.Client != httpClient || httpClient.Transport != fixture || httpClient.Timeout != 11*time.Second ||
			client.BaseURL != baseURL || client.APIKey != "unused-synthetic-key" || httpClient.CheckRedirect(&http.Request{}, nil) != redirectError {
			t.Fatal("account vendor read changed the configured client")
		}
	}
	service, fixture := newAccountVendorFixture(`[]`)
	if vendors, err := service.GetVendorsInfo(""); vendors != nil || err == nil || fixture.calls != 0 {
		t.Fatal("missing member token reached transport")
	}
}

func TestConnectionServiceVendorInfoResponse(t *testing.T) {
	response := `[{"id":9007199254740993,"is_enabled":0,"is_readonly":"1","name":"North","title":"North provider","icon":"pin","hint":"Synthetic hint","created_at":"2026-01-01","updated_at":null,"schema":"opaque schema","credentials":[{"name":"account_id","is_required":false,"default":"","extra":{"exact":9007199254740995,"value":null}},{"name":"username","is_enabled":true,"defaut":"synthetic-default"}]},{"id":"9007199254740997","name":"South","is_enabled":null,"schema":null,"credentials":[]}]`
	service, fixture := newAccountVendorFixture(response)
	vendors, err := service.GetVendorsInfo(fixture.token)
	if err != nil || len(vendors) != 2 || fixture.calls != 1 || !fixture.body.closed {
		t.Fatal("account vendor array failed to decode")
	}
	first, second := vendors[0], vendors[1]
	if first.ID.String() != "9007199254740993" || second.ID.String() != "9007199254740997" || first.Name != "North" || second.Name != "South" ||
		first.IsEnabled == nil || first.IsEnabled.String() != "0" || first.IsReadonly == nil || first.IsReadonly.String() != "1" ||
		second.IsEnabled != nil || second.IsReadonly != nil || first.Title != "North provider" || first.Icon != "pin" || first.Hint != "Synthetic hint" {
		t.Fatal("account vendor order, metadata or numeric precision changed")
	}
	if first.CreatedAt == nil || *first.CreatedAt != "2026-01-01" || first.UpdatedAt != nil || second.CreatedAt != nil ||
		string(first.Schema) != `"opaque schema"` || string(second.Schema) != "null" || len(first.Credentials) != 2 || second.Credentials == nil || len(second.Credentials) != 0 {
		t.Fatal("account vendor optional metadata changed")
	}
	if string(first.Credentials[0]["is_required"]) != "false" || string(first.Credentials[0]["default"]) != `""` ||
		string(first.Credentials[0]["extra"]) != `{"exact":9007199254740995,"value":null}` ||
		string(first.Credentials[1]["is_enabled"]) != "true" || string(first.Credentials[1]["defaut"]) != `"synthetic-default"` {
		t.Fatal("credential metadata keys or raw values changed")
	}
	if _, added := first.Credentials[0]["defaut"]; added {
		t.Fatal("credential key was renamed or invented")
	}
	if _, added := first.Credentials[1]["default"]; added {
		t.Fatal("credential key was renamed or invented")
	}
	for _, tc := range []struct {
		response string
		nilList  bool
	}{
		{`[]`, false}, {`null`, true},
	} {
		service, fixture := newAccountVendorFixture(tc.response)
		vendors, err := service.GetVendorsInfo(fixture.token)
		if err != nil || len(vendors) != 0 || (vendors == nil) != tc.nilList || fixture.calls != 1 || !fixture.body.closed {
			t.Fatal("empty or null vendor array changed")
		}
	}
}

func TestConnectionServiceVendorInfoErrors(t *testing.T) {
	for _, status := range []int{201, 202, 204, 401, 403, 429, 500} {
		response := `{"errors":["synthetic response data"]}`
		service, fixture := newAccountVendorFixture(response)
		fixture.status = status
		vendors, err := service.GetVendorsInfo(fixture.token)
		var statusError *telematics.HTTPError
		if vendors != nil || !errors.As(err, &statusError) || !errors.Is(err, route4me.InvalidStatusCode) || statusError.StatusCode != status ||
			string(statusError.Body) != response || strings.Contains(err.Error(), "synthetic response data") || fixture.calls != 1 || !fixture.body.closed {
			t.Fatalf("HTTP %d error behavior changed", status)
		}
	}
	for _, response := range []string{"", "[", `[] []`, `{}`, `{"vendors":[]}`, `[17]`, `[{"id":1},{"id":false}]`, `[{"credentials":{}}]`, `[{"credentials":[17]}]`} {
		service, fixture := newAccountVendorFixture(response)
		if vendors, err := service.GetVendorsInfo(fixture.token); vendors != nil || err == nil || fixture.calls != 1 || !fixture.body.closed {
			t.Fatal("invalid account vendor response was accepted or exposed partial data")
		}
	}
	for _, status := range []int{200, 500} {
		service, fixture := newAccountVendorFixture("")
		fixture.status = status
		fixture.body.reader = connectionReadFailure{}
		if vendors, err := service.GetVendorsInfo(fixture.token); vendors != nil || !errors.Is(err, io.ErrUnexpectedEOF) || fixture.calls != 1 || !fixture.body.closed {
			t.Fatal("account vendor read error or body closure changed")
		}
	}
	service, fixture := newAccountVendorFixture("")
	failure := connectionTimeout{}
	fixture.transportError = failure
	vendors, err := service.GetVendorsInfo(fixture.token)
	var timeout interface{ Timeout() bool }
	if vendors != nil || !errors.Is(err, failure) || !errors.As(err, &timeout) || !timeout.Timeout() || fixture.calls != 1 ||
		strings.Contains(err.Error(), fixture.token) || strings.Contains(err.Error(), "api_token") || strings.Contains(err.Error(), "example.invalid") {
		t.Fatal("account vendor transport error exposed its URL or lost its cause")
	}
}

func ExampleConnectionService_GetVendorsInfo() {
	// An application uses NewConnectionService(apiKey) and an existing member
	// token. This method sends only that token; no registration call is made.
	// The strict synthetic transport keeps this example entirely in memory.
	service, fixture := newAccountVendorFixture(`[{"id":17,"name":"Example provider","credentials":[{"name":"account_id","is_required":true,"default":""}]}]`)
	vendors, err := service.GetVendorsInfo(fixture.token)
	if err != nil {
		fmt.Println("Account vendor lookup failed")
		return
	}
	for _, vendor := range vendors {
		// Print only non-credential metadata, never the credential schema/defaults.
		fmt.Println(vendor.ID, vendor.Name)
	}
	// Output: 17 Example provider
}
