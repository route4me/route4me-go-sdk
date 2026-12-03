package users_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/users"
)

func deviceLicenseFixture(code int, reply string) (*users.Service, func()) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		if r.Method != http.MethodPost || r.URL.Path != "/api/device/verify_device_license.php" ||
			r.Header.Get("Content-Type") != "application/json" || r.URL.Query().Get("api_key") != "sample" ||
			json.NewDecoder(r.Body).Decode(&body) != nil || len(body) != 3 ||
			body["device_id"] != "example-device" || body["device_type"] != "ipad" || body["format"] != "json" {
			http.Error(w, "invalid device request", http.StatusBadRequest)
			return
		}
		w.WriteHeader(code)
		fmt.Fprint(w, reply)
	}))
	client := route4me.NewClientWithOptions("sample", route4me.DefaultTimeout, server.URL)
	client.Client = server.Client()
	return &users.Service{Client: client}, server.Close
}

func ExampleService_VerifyDeviceLicense() {
	service, done := deviceLicenseFixture(http.StatusOK, `{"status":true}`)
	defer done()
	response, err := service.VerifyDeviceLicense("example-device", "ipad")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(string(response))
	// Output: {"status":true}
}

func TestVerifyDeviceLicenseRawResponse(t *testing.T) {
	for _, tc := range []struct {
		code  int
		reply string
		want  error
	}{
		{http.StatusOK, "plain text", nil},
		{http.StatusForbidden, "access denied", route4me.InvalidStatusCode},
	} {
		service, done := deviceLicenseFixture(tc.code, tc.reply)
		response, err := service.VerifyDeviceLicense("example-device", "ipad")
		done()
		if string(response) != tc.reply || err != tc.want {
			t.Errorf("response = %q, %v; want %q, %v", response, err, tc.reply, tc.want)
		}
	}
}
