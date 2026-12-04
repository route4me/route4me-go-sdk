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

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/users"
)

func newDriverFixture(code int, response string) (*users.Service, *appLicenseBody, *int) {
	client := route4me.NewClientWithOptions("example +&", route4me.DefaultTimeout, "https://api.route4me.com")
	calls := 0
	body := &appLicenseBody{Reader: strings.NewReader(response)}
	client.Client.Transport = userReadTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		if calls != 1 || req.URL.Scheme != "https" || req.URL.Host != "api.route4me.com" || req.Method != http.MethodGet ||
			req.URL.Path != "/api/drivers/view_drivers.php" || req.Body != nil || req.Header.Get("Content-Type") != "" ||
			!reflect.DeepEqual(req.URL.Query(), url.Values{"api_key": {"example +&"}}) {
			return nil, errors.New("unexpected driver request")
		}
		header := http.Header{}
		if code == http.StatusFound {
			header.Set("Location", "/unexpected")
		}
		return &http.Response{StatusCode: code, Header: header, Body: body, Request: req}, nil
	})
	return &users.Service{Client: client}, body, &calls
}

func TestDriverListResponse(t *testing.T) {
	for _, tc := range []struct {
		code  int
		reply string
	}{
		{http.StatusOK, `[{"member_id":9007199254740993,"future_field":null}]`},
		{http.StatusOK, "plain text\n"}, {http.StatusOK, "[]"}, {http.StatusOK, ""},
		{http.StatusForbidden, "denied"}, {http.StatusFound, "redirect"},
	} {
		s, body, calls := newDriverFixture(tc.code, tc.reply)
		got, err := s.GetDrivers()
		if *calls != 1 || !body.closed || string(got) != tc.reply || (tc.code == http.StatusOK && err != nil) || (tc.code != http.StatusOK && !errors.Is(err, route4me.InvalidStatusCode)) {
			t.Fatalf("driver reply = %q, %v", got, err)
		}
	}
}

func TestDriverListErrors(t *testing.T) {
	s, body, _ := newDriverFixture(http.StatusOK, "")
	body.Reader = io.MultiReader(strings.NewReader("part"), appLicenseReadError{})
	got, err := s.GetDrivers()
	if !errors.Is(err, io.ErrUnexpectedEOF) || string(got) != "part" || !body.closed {
		t.Fatalf("read failure = %q, %v", got, err)
	}
	cause := errors.New("transport failure")
	s.Client.Client.Transport = userReadTransport(func(*http.Request) (*http.Response, error) { return nil, cause })
	if got, err := s.GetDrivers(); got != nil || !errors.Is(err, cause) || strings.Contains(err.Error(), "api_key") {
		t.Fatalf("transport failure = %q, %v", got, err)
	}
}

func ExampleService_GetDrivers() {
	service, _, _ := newDriverFixture(http.StatusOK, `[{"member_id":42}]`)
	body, err := service.GetDrivers()
	if err != nil {
		fmt.Println(err)
		return
	}
	var drivers []struct {
		MemberID json.Number `json:"member_id"`
	}
	if err := json.Unmarshal(body, &drivers); err != nil {
		fmt.Println(err)
		return
	}
	for _, driver := range drivers {
		fmt.Println(driver.MemberID)
	}
	// Output: 42
}
