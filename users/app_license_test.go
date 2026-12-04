package users_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/users"
)

type appLicenseBody struct {
	io.Reader
	closed bool
}

func (body *appLicenseBody) Close() error { body.closed = true; return nil }

type appLicenseFixture struct {
	baseURL        *url.URL
	want           users.AppLicensePurchase
	status         int
	headers        http.Header
	body           *appLicenseBody
	transportError error
	cookie         string
	calls          int
}

// This transport validates one request and never delegates to a network.
func (fixture *appLicenseFixture) RoundTrip(request *http.Request) (*http.Response, error) {
	fixture.calls++
	if fixture.calls != 1 || request.Method != http.MethodPost || request.URL.Scheme != fixture.baseURL.Scheme ||
		request.URL.Host != fixture.baseURL.Host || request.URL.EscapedPath() != fixture.baseURL.EscapedPath()+"/api/member/user_license.php" ||
		!reflect.DeepEqual(request.URL.Query(), url.Values{"api_key": {"example +&?=key"}, "format": {"json"}}) ||
		request.Header.Get("Content-Type") != "application/json" || request.Header.Get("Authorization") != "" ||
		request.Header.Get("Cookie") != fixture.cookie || request.Body == nil {
		return nil, errors.New("unexpected app license request")
	}
	defer request.Body.Close()
	data, err := io.ReadAll(request.Body)
	if err != nil || request.ContentLength != int64(len(data)) {
		return nil, errors.New("unexpected app license body length")
	}
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.UseNumber()
	var got map[string]interface{}
	if err := decoder.Decode(&got); err != nil {
		return nil, err
	}
	want := map[string]interface{}{
		"member_id": json.Number(strconv.FormatInt(fixture.want.MemberID, 10)), "session_guid": fixture.want.SessionGUID,
		"device_id": fixture.want.DeviceID, "device_type": fixture.want.DeviceType, "subscription_name": fixture.want.SubscriptionName,
		"token": fixture.want.Token, "payload": fixture.want.Payload, "format": fixture.want.Format,
	}
	var trailing interface{}
	if !reflect.DeepEqual(got, want) || decoder.Decode(&trailing) != io.EOF {
		return nil, errors.New("unexpected app license body fields or values")
	}
	if fixture.transportError != nil {
		return nil, fixture.transportError
	}
	return &http.Response{StatusCode: fixture.status, Header: fixture.headers, Body: fixture.body, Request: request}, nil
}

func newAppLicenseFixture(purchase users.AppLicensePurchase, response string) (*users.Service, *appLicenseFixture) {
	baseURL, err := url.Parse("https://example.invalid/custom")
	if err != nil {
		panic(err)
	}
	fixture := &appLicenseFixture{
		baseURL: baseURL, want: purchase, status: http.StatusOK,
		body: &appLicenseBody{Reader: strings.NewReader(response)},
	}
	client := route4me.NewClientWithOptions("example +&?=key", 7*time.Second, baseURL.String())
	client.Client.Transport = fixture
	return &users.Service{Client: client}, fixture
}

func TestAppLicensePurchaseRequests(t *testing.T) {
	for _, memberID := range []int64{0, 9007199254740993, -9223372036854775808, 9223372036854775807} {
		purchase := users.AppLicensePurchase{
			MemberID: memberID, SessionGUID: "synthetic session +&?=\"雪", DeviceID: "synthetic device/\n\x00",
			DeviceType: "synthetic type", SubscriptionName: "synthetic subscription & <one>", Token: "synthetic token+/=",
			Payload: "{\"opaque receipt\":\"+&?=雪\"}\n", Format: "synthetic format",
		}
		original := purchase
		for _, baseURL := range []string{route4me.BaseURL, "https://api.route4me.com", "https://example.invalid/custom"} {
			service, fixture := newAppLicenseFixture(purchase, "synthetic response")
			var err error
			fixture.baseURL, err = url.Parse(baseURL)
			if err != nil {
				t.Fatal(err)
			}
			service.Client.BaseURL = baseURL
			body, err := service.RecordAppLicensePurchase(&purchase)
			if err != nil || string(body) != "synthetic response" || fixture.calls != 1 || !fixture.body.closed || purchase != original {
				t.Fatalf("purchase recording failed: error=%v, calls=%d, closed=%v", err, fixture.calls, fixture.body.closed)
			}
		}
	}
	// A full typed body preserves every field even when values are empty or zero.
	service, fixture := newAppLicenseFixture(users.AppLicensePurchase{}, "")
	if body, err := service.RecordAppLicensePurchase(&users.AppLicensePurchase{}); err != nil || len(body) != 0 || fixture.calls != 1 || !fixture.body.closed {
		t.Fatalf("empty field values failed: %v", err)
	}
	service, fixture = newAppLicenseFixture(users.AppLicensePurchase{}, "")
	if body, err := service.RecordAppLicensePurchase(nil); body != nil || err == nil || fixture.calls != 0 {
		t.Fatal("nil purchase reached the transport")
	}
}

func TestAppLicensePurchaseClientAndRedirects(t *testing.T) {
	for _, status := range []int{200, 301, 302, 303, 307, 308} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			purchase := users.AppLicensePurchase{MemberID: 17, Token: "synthetic-token", Payload: "synthetic-receipt", Format: "json"}
			service, fixture := newAppLicenseFixture(purchase, "unchanged reply")
			fixture.status = status
			fixture.headers = http.Header{"Location": {"https://store.example.invalid/receipt"}}
			client, httpClient := service.Client, service.Client.Client
			jar, err := cookiejar.New(nil)
			if err != nil {
				t.Fatal(err)
			}
			jar.SetCookies(fixture.baseURL, []*http.Cookie{{Name: "session", Value: "synthetic-cookie", Path: "/"}})
			httpClient.Jar = jar
			fixture.cookie = "session=synthetic-cookie"
			redirectCalls := 0
			originalRedirectError := errors.New("synthetic caller redirect policy")
			httpClient.CheckRedirect = func(*http.Request, []*http.Request) error {
				redirectCalls++
				return originalRedirectError
			}
			body, err := service.RecordAppLicensePurchase(&purchase)
			wantError := error(nil)
			if status != http.StatusOK {
				wantError = route4me.InvalidStatusCode
			}
			if err != wantError || string(body) != "unchanged reply" || fixture.calls != 1 || !fixture.body.closed || redirectCalls != 0 {
				t.Fatalf("response or redirect behavior changed: error=%v, requests=%d, redirects=%d", err, fixture.calls, redirectCalls)
			}
			if service.Client != client || client.Client != httpClient || httpClient.Transport != fixture || httpClient.Timeout != 7*time.Second ||
				httpClient.Jar != jar || client.BaseURL != fixture.baseURL.String() || client.APIKey != "example +&?=key" ||
				httpClient.CheckRedirect == nil || httpClient.CheckRedirect(&http.Request{}, nil) != originalRedirectError || redirectCalls != 1 {
				t.Fatal("configured client, timeout, transport, cookie jar or redirect policy changed")
			}
		})
	}
}

type appLicenseReadError struct{}

func (appLicenseReadError) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestAppLicensePurchaseResponsesAndErrors(t *testing.T) {
	purchase := users.AppLicensePurchase{MemberID: 17, Payload: "not JSON", Format: "json"}
	for _, response := range []string{"", "plain text\n", `{"status":false}`, `{"errors":["synthetic rejection"]}`, "{malformed JSON", "\x00\xffbinary"} {
		service, fixture := newAppLicenseFixture(purchase, response)
		body, err := service.RecordAppLicensePurchase(&purchase)
		if err != nil || string(body) != response || fixture.calls != 1 || !fixture.body.closed {
			t.Fatalf("raw reply changed: %v", err)
		}
	}
	for _, status := range []int{201, 202, 204, 400, 403, 422, 500} {
		response := `{"errors":["synthetic receipt error"]}`
		service, fixture := newAppLicenseFixture(purchase, response)
		fixture.status = status
		body, err := service.RecordAppLicensePurchase(&purchase)
		if err != route4me.InvalidStatusCode || string(body) != response || fixture.calls != 1 || !fixture.body.closed {
			t.Fatalf("HTTP %d result changed: %v", status, err)
		}
	}
	for _, status := range []int{200, 500} {
		service, fixture := newAppLicenseFixture(purchase, "")
		fixture.status = status
		fixture.body.Reader = io.MultiReader(strings.NewReader("partial response"), appLicenseReadError{})
		body, err := service.RecordAppLicensePurchase(&purchase)
		if !errors.Is(err, io.ErrUnexpectedEOF) || string(body) != "partial response" || fixture.calls != 1 || !fixture.body.closed {
			t.Fatalf("HTTP %d partial body/read error changed: %v", status, err)
		}
	}
	service, fixture := newAppLicenseFixture(purchase, "")
	failure := errors.New("synthetic transport failure")
	fixture.transportError = failure
	if body, err := service.RecordAppLicensePurchase(&purchase); body != nil || !errors.Is(err, failure) || fixture.calls != 1 {
		t.Fatal("transport error was lost or request retried")
	}
}

func ExampleService_RecordAppLicensePurchase() {
	// Use a completed app-store purchase receipt, never initiate a store charge
	// here. All values and the response below are synthetic. The fixture creates
	// users.Service with a route4me.Client and replaces its transport in memory.
	purchase := users.AppLicensePurchase{
		MemberID: 101, SessionGUID: "example-session", DeviceID: "example-device", DeviceType: "ipad",
		SubscriptionName: "example-subscription", Token: "example-token", Payload: "example-receipt", Format: "json",
	}
	service, _ := newAppLicenseFixture(purchase, "synthetic acknowledgement")
	response, err := service.RecordAppLicensePurchase(&purchase)
	if err != nil {
		fmt.Println("Receipt recording request failed")
		return
	}
	// Interpret the response using the account's contract; HTTP success alone
	// is not a confirmation that the receipt was accepted.
	fmt.Println("Receipt response:", string(response))
	// Output: Receipt response: synthetic acknowledgement
}
