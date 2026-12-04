package addressbook_test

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
	"github.com/route4me/route4me-go-sdk/addressbook"
)

type groupSearchBody struct {
	io.Reader
	closed bool
}

func (body *groupSearchBody) Close() error {
	body.closed = true
	return nil
}

// groupSearchFixture validates exactly one synthetic request and never
// delegates to the network, including when using the published API host.
func groupSearchFixture(baseURL, wantBody string, status int, response string) (*addressbook.Service, *int, *groupSearchBody) {
	return legacyContactPostFixture(baseURL, "/api/address_book/get_search_group_addresses.php", "", wantBody, status, response)
}

func legacyContactPostFixture(baseURL, path, version, wantBody string, status int, response string) (*addressbook.Service, *int, *groupSearchBody) {
	client := route4me.NewClientWithOptions("example-key", 3*time.Second, baseURL)
	service := &addressbook.Service{Client: client}
	expected, err := url.Parse(baseURL)
	if err != nil {
		panic(err)
	}
	calls := 0
	query := url.Values{"api_key": {"example-key"}, "format": {"json"}}
	if version != "" {
		query.Set("app_version", version)
	}
	body := &groupSearchBody{Reader: strings.NewReader(response)}
	client.Client.Transport = v5DeletionTransport(func(request *http.Request) (*http.Response, error) {
		calls++
		if calls != 1 || request.Method != http.MethodPost || request.URL.Scheme != expected.Scheme || request.URL.Host != expected.Host ||
			request.URL.EscapedPath() != expected.EscapedPath()+path || !reflect.DeepEqual(request.URL.Query(), query) ||
			request.Header.Get("Content-Type") != "application/json" || request.Body == nil {
			return nil, errors.New("unexpected legacy contact POST request")
		}
		defer request.Body.Close()
		sent, err := io.ReadAll(request.Body)
		if err != nil || strings.TrimSpace(string(sent)) != wantBody || request.ContentLength != int64(len(sent)) {
			return nil, errors.New("unexpected legacy contact POST body")
		}
		return &http.Response{StatusCode: status, Body: body}, nil
	})
	return service, &calls, body
}

func TestAddressBookSearchByGroupRequest(t *testing.T) {
	for _, baseURL := range []string{"https://api.route4me.com", "https://example.invalid/custom"} {
		for _, tc := range []struct {
			fields []string
			body   string
		}{
			{nil, `{"group_id":"group/+?\u0026=%"}`},
			{[]string{}, `{"fields":[],"group_id":"group/+?\u0026=%"}`},
			{[]string{"address_id", "address_alias", "custom_data.key", "address_id"}, `{"fields":["address_id","address_alias","custom_data.key","address_id"],"group_id":"group/+?\u0026=%"}`},
		} {
			var before []string
			if tc.fields != nil {
				before = make([]string, len(tc.fields))
				copy(before, tc.fields)
			}
			service, calls, body := groupSearchFixture(baseURL, tc.body, 200, `{"results":[],"total":0}`)
			client := service.Client.Client
			page, err := service.GetContactsByGroup("group/+?&=%", tc.fields)
			if err != nil || page == nil || page.Results == nil || len(page.Results) != 0 || *calls != 1 || !body.closed {
				t.Fatalf("group search = (%v, %v), calls=%d, closed=%v", page, err, *calls, body.closed)
			}
			if service.Client.Client != client || client.Timeout != 3*time.Second || service.Client.BaseURL != baseURL || !reflect.DeepEqual(tc.fields, before) {
				t.Fatal("group search changed its fields, configured HTTP client or base URL")
			}
		}
	}
}

func TestAddressBookSearchByGroupResponse(t *testing.T) {
	response := `{"results":[[9007199254740993,"North Depot",null],{"address_id":9007199254740995,"address_alias":"South Depot","custom":{"number":9007199254740997,"enabled":false}},[9007199254740993,"North Depot",null]],"total":9007199254740999,"fields":["address_id","address_alias","custom"],"index_query":"opaque query metadata"}`
	service, calls, body := groupSearchFixture("https://example.invalid", `{"fields":["address_id"],"group_id":"group-one"}`, 200, response)
	page, err := service.GetContactsByGroup("group-one", []string{"address_id"})
	if err != nil || page == nil || *calls != 1 || !body.closed {
		t.Fatalf("group response = (%v, %v)", page, err)
	}
	wantRows := []json.RawMessage{
		json.RawMessage(`[9007199254740993,"North Depot",null]`),
		json.RawMessage(`{"address_id":9007199254740995,"address_alias":"South Depot","custom":{"number":9007199254740997,"enabled":false}}`),
		json.RawMessage(`[9007199254740993,"North Depot",null]`),
	}
	if page.Total != 9007199254740999 || page.IndexQuery != "opaque query metadata" ||
		!reflect.DeepEqual(page.Fields, []string{"address_id", "address_alias", "custom"}) || !reflect.DeepEqual(page.Results, wantRows) {
		t.Fatal("group search lost projected/object rows, precision, order or metadata")
	}
	var contact addressbook.Contact
	if err := json.Unmarshal(page.Results[1], &contact); err != nil || contact.ID != 9007199254740995 || contact.Alias != "South Depot" {
		t.Fatalf("contact row = (%+v, %v)", contact, err)
	}
	page.Results[0][1] = '8'
	if string(page.Results[2]) != `[9007199254740993,"North Depot",null]` {
		t.Fatal("duplicate rows share mutable storage")
	}
}

func TestAddressBookSearchByGroupEmptyResponse(t *testing.T) {
	for _, tc := range []struct {
		response string
		nilRows  bool
	}{
		{`{"results":[],"total":0,"index_query":""}`, false},
		{`{"results":null,"total":0}`, true},
		{`{}`, true},
	} {
		service, calls, body := groupSearchFixture("https://example.invalid", `{"group_id":"group-one"}`, 200, tc.response)
		page, err := service.GetContactsByGroup("group-one", nil)
		if err != nil || page == nil || len(page.Results) != 0 || (page.Results == nil) != tc.nilRows || page.Total != 0 || page.Fields != nil || *calls != 1 || !body.closed {
			t.Fatalf("empty group response = (%v, %v)", page, err)
		}
	}
}

func TestAddressBookSearchByGroupErrors(t *testing.T) {
	for _, tc := range []struct {
		status  int
		body    string
		message string
	}{
		{201, `{}`, "Invalid status code"},
		{204, "", "Invalid status code"},
		{400, `{"errors":["synthetic group rejection"]}`, "synthetic group rejection"},
		{404, "missing", "Invalid status code"},
		{503, `{}`, "Invalid status code"},
	} {
		service, calls, body := groupSearchFixture("https://example.invalid", `{"group_id":"group-one"}`, tc.status, tc.body)
		page, err := service.GetContactsByGroup("group-one", nil)
		if page != nil || err == nil || err.Error() != tc.message || *calls != 1 || !body.closed {
			t.Fatalf("HTTP failure = (%v, %v)", page, err)
		}
	}
	for _, response := range []string{"", "{", "null", "[]", `17`, `{} {}`, `{"results":"bad"}`, `{"total":"bad"}`, `{"fields":[17]}`} {
		service, calls, body := groupSearchFixture("https://example.invalid", `{"group_id":"group-one"}`, 200, response)
		if page, err := service.GetContactsByGroup("group-one", nil); page != nil || err == nil || *calls != 1 || !body.closed {
			t.Fatalf("invalid JSON = (%v, %v)", page, err)
		}
	}
	service, calls, body := groupSearchFixture("https://example.invalid", `{"group_id":"group-one"}`, 200, "")
	body.Reader = io.MultiReader(strings.NewReader(`{}`), v5DeletionBrokenBody{})
	if page, err := service.GetContactsByGroup("group-one", nil); page != nil || !errors.Is(err, io.ErrUnexpectedEOF) || *calls != 1 || !body.closed {
		t.Fatalf("body-read failure = (%v, %v)", page, err)
	}
	service, calls, _ = groupSearchFixture("https://example.invalid", `{"group_id":"group-one"}`, 200, `{}`)
	failure := errors.New("synthetic group-search transport failure")
	service.Client.Client.Transport = v5DeletionTransport(func(*http.Request) (*http.Response, error) {
		*calls++
		return nil, failure
	})
	if page, err := service.GetContactsByGroup("group-one", nil); page != nil || !errors.Is(err, failure) || *calls != 1 {
		t.Fatalf("transport failure = (%v, %v)", page, err)
	}
	service, calls, _ = groupSearchFixture("https://example.invalid", "", 200, `{}`)
	if page, err := service.GetContactsByGroup("", nil); page != nil || err == nil || *calls != 0 {
		t.Fatal("empty group ID was accepted or made a request")
	}
}

func ExampleService_GetContactsByGroup() {
	// The transport supplies synthetic data. In an application, initialize
	// Service.Client with your API key and https://api.route4me.com as base URL.
	fields := []string{"address_id", "address_alias"}
	service, _, _ := groupSearchFixture("https://example.invalid", `{"fields":["address_id","address_alias"],"group_id":"group-one"}`,
		200, `{"results":[[101,"North Depot"]],"total":1,"index_query":"synthetic metadata"}`)
	page, err := service.GetContactsByGroup("group-one", fields)
	if err != nil {
		fmt.Println("Group search failed:", err)
		return
	}
	// This response omits field names; use the requested projection order.
	fmt.Println(fields, "of", page.Total)
	for _, row := range page.Results {
		fmt.Println(string(row))
	}
	// Output:
	// [address_id address_alias] of 1
	// [101,"North Depot"]
}

func ExampleService_GetContactsByGroup_contacts() {
	service, _, _ := groupSearchFixture("https://example.invalid", `{"group_id":"group-one"}`,
		200, `{"results":[{"address_id":101,"address_alias":"North Depot"}],"total":1}`)
	page, err := service.GetContactsByGroup("group-one", nil)
	if err != nil {
		fmt.Println("Group search failed:", err)
		return
	}
	for _, row := range page.Results {
		var contact addressbook.Contact
		if err := json.Unmarshal(row, &contact); err != nil {
			fmt.Println("Decode contact failed:", err)
			return
		}
		fmt.Printf("%d: %s\n", contact.ID, contact.Alias)
	}
	// Output: 101: North Depot
}
