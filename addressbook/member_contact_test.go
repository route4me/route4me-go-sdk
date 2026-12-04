package addressbook_test

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/addressbook"
)

// memberContactFixture checks one complete request and never delegates to a
// network transport. A nil member also checks the existing Add wire contract.
func memberContactFixture(baseURL string, member *uint64, wantBody string, status int, response string) (*addressbook.Service, *int, *groupSearchBody) {
	client := route4me.NewClientWithOptions("example-key", 3*time.Second, baseURL)
	expected, err := url.Parse(baseURL)
	if err != nil {
		panic(err)
	}
	query := url.Values{"api_key": {"example-key"}, "format": {"json"}}
	if member != nil {
		query.Set("member_id", strconv.FormatUint(*member, 10))
	}
	calls := 0
	body := &groupSearchBody{Reader: strings.NewReader(response)}
	client.Client.Transport = v5DeletionTransport(func(request *http.Request) (*http.Response, error) {
		calls++
		if calls != 1 || request.Method != http.MethodPost || request.URL.Scheme != expected.Scheme || request.URL.Host != expected.Host ||
			request.URL.EscapedPath() != expected.EscapedPath()+"/api.v4/address_book.php" || !reflect.DeepEqual(request.URL.Query(), query) ||
			request.Header.Get("Content-Type") != "application/json" || request.Body == nil {
			return nil, errors.New("unexpected member contact request")
		}
		defer request.Body.Close()
		sent, err := io.ReadAll(request.Body)
		if err != nil || strings.TrimSpace(string(sent)) != wantBody || request.ContentLength != int64(len(sent)) {
			return nil, errors.New("unexpected member contact body")
		}
		return &http.Response{StatusCode: status, Body: body}, nil
	})
	return &addressbook.Service{Client: client}, &calls, body
}

func TestAddressBookAddForMemberRequest(t *testing.T) {
	for _, baseURL := range []string{"https://api.route4me.com", "https://example.invalid/custom"} {
		for _, memberID := range []uint64{0, 17, 9007199254740993, 18446744073709551615} {
			wantBody := fmt.Sprintf(`{"address_1":"","cached_lat":0,"cached_lng":0,"member_id":%d}`, memberID)
			service, calls, body := memberContactFixture(baseURL, &memberID, wantBody, 200, `{"address_id":9007199254740995,"address_alias":"North Depot","cached_lat":40.25,"cached_lng":-74.5}`)
			client := service.Client.Client
			input := &addressbook.Contact{}
			contact, err := service.AddForMember(memberID, input)
			if err != nil || contact == nil || contact.ID != 9007199254740995 || contact.Alias != "North Depot" || contact.CachedLat != 40.25 || contact.CachedLng != -74.5 || *calls != 1 || !body.closed {
				t.Fatalf("member contact = (%v, %v), calls=%d, closed=%v", contact, err, *calls, body.closed)
			}
			if *input != (addressbook.Contact{}) || contact == input || service.Client.Client != client || client.Timeout != 3*time.Second || service.Client.BaseURL != baseURL {
				t.Fatal("member contact changed its input or configured client")
			}
		}
	}
}

func TestAddressBookAddForMemberContactFields(t *testing.T) {
	memberID := uint64(9007199254740993)
	input := &addressbook.Contact{
		ID: 18446744073709551615, Group: "group-one", Alias: "Depot", Address1: "101 Example Street", Address2: "Unit 2",
		FirstName: "Example", LastName: "Contact", Email: "contact@example.invalid", PhoneNumber: "example-phone",
		City: "Example City", StateID: "EX", CountryID: "XX", ZIP: "00000", CachedLat: 40.25, CachedLng: -74.5,
		Icon: "circle", Color: "blue", CurbsideLat: 40.5, CurbsideLng: -74.25,
	}
	before := *input
	contactBody := `{"address_id":18446744073709551615,"address_group":"group-one","address_alias":"Depot","address_1":"101 Example Street","address_2":"Unit 2","first_name":"Example","last_name":"Contact","address_email":"contact@example.invalid","address_phone_number":"example-phone","address_city":"Example City","address_state_id":"EX","address_country_id":"XX","address_zip":"00000","cached_lat":40.25,"cached_lng":-74.5,"address_icon":"circle","color":"blue","curbside_lat":40.5,"curbside_lng":-74.25}`
	wantBody := strings.TrimSuffix(contactBody, "}") + `,"member_id":9007199254740993}`
	service, calls, body := memberContactFixture("https://example.invalid", &memberID, wantBody, 200, contactBody)
	contact, err := service.AddForMember(memberID, input)
	if err != nil || contact == nil || *contact != before || *input != before || contact == input || *calls != 1 || !body.closed {
		t.Fatalf("contact fields = (%v, %v)", contact, err)
	}
	// The original method still sends only Contact fields, with no member query.
	service, calls, body = memberContactFixture("https://example.invalid", nil, contactBody, 200, contactBody)
	contact, err = service.Add(input)
	if err != nil || contact == nil || *contact != before || *input != before || *calls != 1 || !body.closed {
		t.Fatalf("legacy Add changed = (%v, %v)", contact, err)
	}
}

func TestAddressBookAddForMemberResponse(t *testing.T) {
	memberID := uint64(17)
	for _, response := range []string{`{}`, `{"address_id":0}`, `{"member_id":17,"unknown":{"nested":true}}`} {
		service, calls, body := memberContactFixture("https://example.invalid", &memberID, `{"address_1":"","cached_lat":0,"cached_lng":0,"member_id":17}`, 200, response)
		contact, err := service.AddForMember(memberID, &addressbook.Contact{})
		if err != nil || contact == nil || *contact != (addressbook.Contact{}) || *calls != 1 || !body.closed {
			t.Fatalf("empty contact object = (%v, %v)", contact, err)
		}
	}
}

func TestAddressBookAddForMemberErrors(t *testing.T) {
	memberID := uint64(17)
	wantBody := `{"address_1":"","cached_lat":0,"cached_lng":0,"member_id":17}`
	for _, tc := range []struct {
		status  int
		body    string
		message string
	}{
		{201, `{}`, "Invalid status code"},
		{204, "", "Invalid status code"},
		{400, `{"errors":["synthetic contact rejection"]}`, "synthetic contact rejection"},
		{404, "missing", "Invalid status code"},
		{503, `{}`, "Invalid status code"},
	} {
		service, calls, body := memberContactFixture("https://example.invalid", &memberID, wantBody, tc.status, tc.body)
		contact, err := service.AddForMember(memberID, &addressbook.Contact{})
		if contact != nil || err == nil || err.Error() != tc.message || *calls != 1 || !body.closed {
			t.Fatalf("HTTP failure = (%v, %v)", contact, err)
		}
	}
	for _, response := range []string{"", "{", "null", "[]", `17`, `{} {}`, `{"address_id":-1}`, `{"address_id":18446744073709551616}`, `{"address_id":"17"}`, `{"cached_lat":"bad"}`} {
		service, calls, body := memberContactFixture("https://example.invalid", &memberID, wantBody, 200, response)
		if contact, err := service.AddForMember(memberID, &addressbook.Contact{}); contact != nil || err == nil || *calls != 1 || !body.closed {
			t.Fatalf("invalid contact = (%v, %v)", contact, err)
		}
	}
	service, calls, body := memberContactFixture("https://example.invalid", &memberID, wantBody, 200, "")
	body.Reader = io.MultiReader(strings.NewReader(`{}`), v5DeletionBrokenBody{})
	if contact, err := service.AddForMember(memberID, &addressbook.Contact{}); contact != nil || !errors.Is(err, io.ErrUnexpectedEOF) || *calls != 1 || !body.closed {
		t.Fatalf("body-read failure = (%v, %v)", contact, err)
	}
	service, calls, _ = memberContactFixture("https://example.invalid", &memberID, wantBody, 200, `{}`)
	failure := errors.New("synthetic member contact transport failure")
	service.Client.Client.Transport = v5DeletionTransport(func(*http.Request) (*http.Response, error) {
		*calls++
		return nil, failure
	})
	if contact, err := service.AddForMember(memberID, &addressbook.Contact{}); contact != nil || !errors.Is(err, failure) || *calls != 1 {
		t.Fatalf("transport failure = (%v, %v)", contact, err)
	}
	service, calls, _ = memberContactFixture("https://example.invalid", &memberID, "", 200, `{}`)
	if contact, err := service.AddForMember(memberID, nil); contact != nil || err == nil || *calls != 0 {
		t.Fatal("nil contact was accepted or made a request")
	}
}

func ExampleService_AddForMember() {
	// This transport supplies synthetic data. Configure Service.Client with
	// your API key and https://api.route4me.com for application requests.
	memberID := uint64(17)
	service, _, _ := memberContactFixture("https://example.invalid", &memberID,
		`{"address_alias":"North Depot","address_1":"101 Example Street","cached_lat":40.25,"cached_lng":-74.5,"member_id":17}`,
		200, `{"address_id":101,"address_alias":"North Depot"}`)
	contact, err := service.AddForMember(memberID, &addressbook.Contact{
		Alias: "North Depot", Address1: "101 Example Street", CachedLat: 40.25, CachedLng: -74.5,
	})
	if err != nil {
		fmt.Println("Create member contact failed:", err)
		return
	}
	fmt.Printf("Created %d: %s for member %d\n", contact.ID, contact.Alias, memberID)
	// Output: Created 101: North Depot for member 17
}
