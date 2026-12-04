package users_test

import (
	"bytes"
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

func geofenceFixture(want users.AccountGeofenceSettings, code int, response string) (*users.Service, *int, *appLicenseBody) {
	client := route4me.NewClientWithOptions("example &key", 0, "https://api.route4me.com")
	service := &users.Service{Client: client}
	calls := 0
	body := &appLicenseBody{Reader: strings.NewReader(response)}
	client.Client.Transport = userReadTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if calls != 1 || r.Method != http.MethodPost || r.URL.Host != "api.route4me.com" || r.URL.Path != "/actions/myAccount_settings_action.php" ||
			r.URL.RawQuery != "api_key=example+%26key" || r.Body == nil {
			return nil, errors.New("unexpected geofence request")
		}
		defer r.Body.Close()
		if err := r.ParseMultipartForm(4096); err != nil {
			return nil, err
		}
		fields := url.Values{"geofence_type": {want.Type}, "geofence_size": {want.Size}, "geofence_time_on_site": {want.TimeOnSite}}
		if r.MultipartForm == nil || len(r.MultipartForm.File) != 0 || !reflect.DeepEqual(url.Values(r.MultipartForm.Value), fields) {
			return nil, errors.New("unexpected geofence form fields")
		}
		return &http.Response{StatusCode: code, Header: http.Header{"Location": {"https://unused.invalid/"}}, Body: body, Request: r}, nil
	})
	return service, &calls, body
}

func TestAccountGeofenceSettings(t *testing.T) {
	settings := users.AccountGeofenceSettings{Type: "circle", Size: "0250", TimeOnSite: "0"}
	for _, code := range []int{200, 302, 307, 422} {
		const payload = "opaque response\x00"
		service, calls, body := geofenceFixture(settings, code, payload)
		raw, err := service.UpdateAccountGeofenceSettings(settings)
		if !bytes.Equal(raw, []byte(payload)) || *calls != 1 || !body.closed ||
			(code == 200 && err != nil) || (code != 200 && !errors.Is(err, route4me.InvalidStatusCode)) {
			t.Fatalf("unexpected response for HTTP %d", code)
		}
	}
	service, calls, body := geofenceFixture(settings, 200, "")
	body.Reader = io.MultiReader(strings.NewReader("partial"), appLicenseReadError{})
	raw, err := service.UpdateAccountGeofenceSettings(settings)
	if string(raw) != "partial" || !errors.Is(err, io.ErrUnexpectedEOF) || *calls != 1 || !body.closed {
		t.Fatal("partial read not preserved")
	}
	service, calls, _ = geofenceFixture(settings, 200, "")
	service.Client.APIKey = ""
	if result, err := service.UpdateAccountGeofenceSettings(settings); result != nil || err == nil || *calls != 0 {
		t.Fatal("missing key reached transport")
	}
}

func ExampleService_UpdateAccountGeofenceSettings() {
	settings := users.AccountGeofenceSettings{Type: "circle", Size: "250", TimeOnSite: "0"}
	service, _, _ := geofenceFixture(settings, 200, "accepted")
	raw, err := service.UpdateAccountGeofenceSettings(settings)
	if err == nil {
		fmt.Println(string(raw))
	}
	// Output: accepted
}
