package telematics_test

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/telematics"
)

type connectionFixture struct {
	method, path string
	query, form  url.Values
	response     string
	status       int
	transportErr error
	responseBody io.ReadCloser
	calls        int
}

func (fixture *connectionFixture) RoundTrip(request *http.Request) (*http.Response, error) {
	fixture.calls++
	if request.Body != nil {
		defer request.Body.Close()
	}
	if request.URL.Scheme != "https" || request.URL.Host != "example.invalid" ||
		request.Method != fixture.method || request.URL.Path != fixture.path ||
		!reflect.DeepEqual(request.URL.Query(), fixture.query) {
		return nil, fmt.Errorf("unexpected connection request")
	}
	var body []byte
	if request.Body != nil {
		var err error
		body, err = io.ReadAll(request.Body)
		if err != nil {
			return nil, err
		}
	}
	if fixture.form == nil {
		if len(body) != 0 || request.Header.Get("Content-Type") != "" {
			return nil, fmt.Errorf("unexpected connection body")
		}
	} else {
		if request.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
			return nil, fmt.Errorf("unexpected connection content type")
		}
		form, err := url.ParseQuery(string(body))
		if err != nil || !reflect.DeepEqual(form, fixture.form) {
			return nil, fmt.Errorf("unexpected connection form")
		}
	}
	if fixture.transportErr != nil {
		return nil, fixture.transportErr
	}
	bodyReader := fixture.responseBody
	if bodyReader == nil {
		bodyReader = io.NopCloser(strings.NewReader(fixture.response))
	}
	return &http.Response{
		StatusCode: fixture.status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       bodyReader,
		Request:    request,
	}, nil
}

// The fixture never sends network requests. An application can instead create
// the service with telematics.NewConnectionService(apiKey) and use the token
// returned by RegisterMember. Tokens and vendor credentials should not be logged.
func newConnectionFixture(method, path string, query, form url.Values, response string) (*telematics.ConnectionService, *connectionFixture) {
	if query == nil {
		query = url.Values{}
	}
	query.Set("api_key", "example-key")
	query.Set("format", "json")
	fixture := &connectionFixture{method: method, path: path, query: query, form: form, response: response, status: http.StatusOK}
	service := telematics.NewConnectionServiceWithOptions("example-key", route4me.DefaultTimeout, "https://example.invalid")
	service.Client.Client.Transport = fixture
	return service, fixture
}

func ExampleConnectionService_RegisterMember() {
	service, _ := newConnectionFixture(http.MethodGet, "/api.v4/telematics/register.php",
		url.Values{"member_id": []string{"17"}}, nil, `{"id":17,"api_token":"example-token"}`)
	member, err := service.RegisterMember(17)
	if err != nil {
		fmt.Println("Registration failed:", err)
		return
	}
	fmt.Println("Registered member:", member.ID)
	// Output: Registered member: 17
}

func ExampleConnectionService_List() {
	service, _ := newConnectionFixture(http.MethodGet, "/api.v4/telematics/connections.php",
		url.Values{"api_token": []string{"example-token"}}, nil, `[{"name":"East fleet"},{"name":"West fleet"}]`)
	connections, err := service.List("example-token")
	if err != nil {
		fmt.Println("Connection listing failed:", err)
		return
	}
	for _, connection := range connections {
		fmt.Println(connection.Name)
	}
	// Output:
	// East fleet
	// West fleet
}

func ExampleConnectionService_Get() {
	service, _ := newConnectionFixture(http.MethodGet, "/api.v4/telematics/connections.php",
		url.Values{"api_token": []string{"example-token"}, "connection_token": []string{"example-connection"}}, nil,
		`{"name":"East fleet"}`)
	connection, err := service.Get("example-token", "example-connection")
	if err != nil {
		fmt.Println("Connection lookup failed:", err)
		return
	}
	fmt.Println("Connection:", connection.Name)
	// Output: Connection: East fleet
}

func ExampleConnectionService_Create() {
	service, _ := newConnectionFixture(http.MethodPost, "/api.v4/telematics/connections.php",
		url.Values{"api_token": []string{"example-token"}},
		url.Values{"name": []string{"East fleet"}, "vendor_id": []string{"7"}, "account_id": []string{"example-account"}},
		`{"name":"East fleet","vendor_id":7}`)
	name, accountID, vendorID := "East fleet", "example-account", int64(7)
	connection, err := service.Create("example-token", &telematics.ConnectionParameters{
		Name: &name, AccountID: &accountID, VendorID: &vendorID,
	})
	if err != nil {
		fmt.Println("Connection creation failed:", err)
		return
	}
	fmt.Println("Created connection:", connection.Name)
	// Output: Created connection: East fleet
}

// Update sends false explicitly; leaving IsEnabled nil would omit that setting.
func ExampleConnectionService_Update() {
	service, _ := newConnectionFixture(http.MethodPut, "/api.v4/telematics/connections.php",
		url.Values{"api_token": []string{"example-token"}, "connection_token": []string{"example-connection"}},
		url.Values{"is_enabled": []string{"0"}}, `{"name":"East fleet","is_enabled":false}`)
	enabled := false
	connection, err := service.Update("example-token", "example-connection", &telematics.ConnectionParameters{IsEnabled: &enabled})
	if err != nil {
		fmt.Println("Connection update failed:", err)
		return
	}
	fmt.Println("Updated connection:", connection.Name)
	// Output: Updated connection: East fleet
}

func ExampleConnectionService_Delete() {
	service, _ := newConnectionFixture(http.MethodDelete, "/api.v4/telematics/connections.php",
		url.Values{"api_token": []string{"example-token"}, "connection_token": []string{"example-connection"}}, nil,
		`{"name":"East fleet"}`)
	connection, err := service.Delete("example-token", "example-connection")
	if err != nil {
		fmt.Println("Connection deletion failed:", err)
		return
	}
	fmt.Println("Deleted connection:", connection.Name)
	// Output: Deleted connection: East fleet
}
