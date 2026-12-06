package users_test

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/users"
)

// Account examples use the published API host and intercept every request before
// it reaches the network. The expected form values are synthetic.
func accountFormExample(path, plan string, fields url.Values, response string) *users.Service {
	client := route4me.NewClientWithOptions("example-key", route4me.DefaultTimeout, "https://api.route4me.com")
	query := url.Values{"api_key": {"example-key"}, "format": {"json"}}
	if plan != "" {
		query.Set("plan", plan)
	}
	client.Client.Transport = userReadTransport(func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodPost || r.URL.Scheme != "https" || r.URL.Host != "api.route4me.com" ||
			r.URL.Path != path || !reflect.DeepEqual(r.URL.Query(), query) || r.Body == nil {
			return nil, errors.New("unexpected account request")
		}
		defer r.Body.Close()
		if err := r.ParseMultipartForm(4096); err != nil {
			return nil, err
		}
		defer r.MultipartForm.RemoveAll()
		if len(r.MultipartForm.File) != 0 || !reflect.DeepEqual(url.Values(r.MultipartForm.Value), fields) {
			return nil, errors.New("unexpected account form")
		}
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(response)), Request: r}, nil
	})
	return &users.Service{Client: client}
}

func ExampleService_Authenticate() {
	service := accountFormExample("/actions/authenticate.php", "", url.Values{
		"strEmail": {"operator@example.invalid"}, "strPassword": {"example only"}, "format": {"json"},
	}, `{"status":true,"member_id":"17"}`)

	session, err := service.Authenticate("operator@example.invalid", "example only")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(session.Status, session.MemberID)
	// Output: true 17
}

func ExampleService_Create() {
	service := accountFormExample("/actions/register_action.php", "example-plan", url.Values{
		"strIndustry": {"Delivery"}, "strFirstName": {"Sam"}, "strLastName": {"Example"},
		"strEmail": {"operator@example.invalid"}, "strPassword_1": {"example only"}, "strPassword_2": {"example only"},
		"chkTerms": {"1"}, "device_type": {"web"}, "format": {"json"},
	}, `{"status":true}`)

	created, err := service.Create(&users.Account{
		Industry: "Delivery", FirstName: "Sam", LastName: "Example",
		Email: "operator@example.invalid", Password: "example only", AcceptTOS: true, Plan: "example-plan",
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(created)
	// Output: true
}

func ExampleService_RegisterToWebinar() {
	// The legacy JSON action spells the date field "webiinar_date".
	const payload = `{"email_address":"visitor@example.invalid","first_name":"Sam","last_name":"Example","phone_number":"555-0100","company_name":"Example","member_id":"17","webiinar_date":"2027-01-15"}`
	service, fixture := newV4MemberFixture(http.MethodPost, payload, `{"status":true}`)
	fixture.path = "/actions/webinar_register.php"

	registered, err := service.RegisterToWebinar(&users.WebinarRegistration{
		EmailAddress: "visitor@example.invalid", FirstName: "Sam", LastName: "Example",
		PhoneNumber: "555-0100", CompanyName: "Example", MemberID: "17", WebiinarDate: "2027-01-15",
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(registered)
	// Output: true
}
