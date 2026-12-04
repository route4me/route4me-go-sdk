package addressbook_test

import (
	"encoding/json"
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

type v5LookupBody struct {
	io.Reader
	closed bool
}

func (body *v5LookupBody) Close() error {
	body.closed = true
	return nil
}

// v5LookupFixture validates one complete request and never delegates to a
// network transport. An empty baseURL tests the production default safely.
func v5LookupFixture(method, baseURL string, query url.Values, wantBody string, status int, response string) (*addressbook.V5Service, *int, *v5LookupBody) {
	var service *addressbook.V5Service
	if baseURL == "" {
		service = addressbook.NewV5Service("example-key")
		baseURL = "https://wh.route4me.com/modules"
	} else {
		service = addressbook.NewV5ServiceWithOptions("example-key", 3*time.Second, baseURL)
	}
	expected, err := url.Parse(baseURL)
	if err != nil {
		panic(err)
	}
	wantQuery := url.Values{"api_key": {"example-key"}, "format": {"json"}}
	for key, values := range query {
		wantQuery[key] = append([]string(nil), values...)
	}
	calls := 0
	body := &v5LookupBody{Reader: strings.NewReader(response)}
	service.Client.Client.Transport = v5DeletionTransport(func(request *http.Request) (*http.Response, error) {
		calls++
		if calls != 1 || request.Method != method || request.URL.Scheme != expected.Scheme ||
			request.URL.Host != expected.Host || request.URL.EscapedPath() != expected.EscapedPath()+"/api/v5.0/address-book/addresses/show" ||
			!reflect.DeepEqual(request.URL.Query(), wantQuery) {
			return nil, errors.New("unexpected v5 address-book lookup request")
		}
		var sent []byte
		if request.Body != nil {
			defer request.Body.Close()
			var err error
			sent, err = io.ReadAll(request.Body)
			if err != nil {
				return nil, err
			}
		}
		contentType := ""
		if method == http.MethodPost {
			contentType = "application/json"
		}
		if request.Header.Get("Content-Type") != contentType || request.ContentLength != int64(len(sent)) ||
			strings.TrimSpace(string(sent)) != wantBody {
			return nil, errors.New("unexpected v5 address-book lookup body")
		}
		return &http.Response{StatusCode: status, Body: body}, nil
	})
	return service, &calls, body
}

func TestV5AddressBookLookupRequests(t *testing.T) {
	for _, baseURL := range []string{"", "https://example.invalid/custom/modules"} {
		for _, id := range []int64{0, 9007199254740993, -9223372036854775808, 9223372036854775807} {
			service, calls, body := v5LookupFixture(http.MethodGet, baseURL,
				url.Values{"address_id": {strconv.FormatInt(id, 10)}}, "", 200, `{"address_id":17}`)
			client := service.Client.Client
			result, err := service.GetByID(id)
			if err != nil || string(result["address_id"]) != "17" || *calls != 1 || !body.closed {
				t.Fatalf("single lookup = (%v, %v), calls=%d, closed=%v", result, err, *calls, body.closed)
			}
			wantTimeout := 3 * time.Second
			if baseURL == "" {
				wantTimeout = route4me.DefaultTimeout
			}
			if service.Client.Client != client || client.Timeout != wantTimeout {
				t.Fatal("lookup changed the configured HTTP client or timeout")
			}
		}
		for _, tc := range []struct {
			ids  []int64
			body string
		}{
			{nil, `{"address_ids":[]}`},
			{[]int64{}, `{"address_ids":[]}`},
			{[]int64{9007199254740993, 0, 17, 9007199254740993, -9223372036854775808, 9223372036854775807}, `{"address_ids":[9007199254740993,0,17,9007199254740993,-9223372036854775808,9223372036854775807]}`},
		} {
			var before []int64
			if tc.ids != nil {
				before = make([]int64, len(tc.ids))
				copy(before, tc.ids)
			}
			service, calls, body := v5LookupFixture(http.MethodPost, baseURL, nil, tc.body, 200, `{"results":[],"total":0}`)
			client := service.Client.Client
			result, err := service.GetByIDs(tc.ids)
			if err != nil || result == nil || result.Results == nil || len(result.Results) != 0 || result.Total == nil || result.Total.String() != "0" || *calls != 1 || !body.closed {
				t.Fatalf("multiple lookup = (%v, %v), calls=%d, closed=%v", result, err, *calls, body.closed)
			}
			wantTimeout := 3 * time.Second
			if baseURL == "" {
				wantTimeout = route4me.DefaultTimeout
			}
			if service.Client.Client != client || client.Timeout != wantTimeout || !reflect.DeepEqual(tc.ids, before) {
				t.Fatal("lookup changed the input IDs, configured client or timeout")
			}
		}
	}
}

func TestV5AddressBookLookupResponses(t *testing.T) {
	contact := `{"address_id":9007199254740993,"member_id":"9007199254740995","cached_lat":40.1234567890123456789,"created_timestamp":1700000000,"address_2":null,"schedule":[],"address_custom_data":{"number":9007199254740997,"enabled":false},"future_field":{"values":[1,null,"x"]}}`
	service, calls, body := v5LookupFixture(http.MethodGet, "https://example.invalid/modules", url.Values{"address_id": {"17"}}, "", 200, contact)
	result, err := service.GetByID(17)
	if err != nil || *calls != 1 || !body.closed {
		t.Fatalf("single response = (%v, %v)", result, err)
	}
	want := map[string]string{
		"address_id":          "9007199254740993",
		"member_id":           `"9007199254740995"`,
		"cached_lat":          "40.1234567890123456789",
		"created_timestamp":   "1700000000",
		"address_2":           "null",
		"schedule":            "[]",
		"address_custom_data": `{"number":9007199254740997,"enabled":false}`,
		"future_field":        `{"values":[1,null,"x"]}`,
	}
	for field, value := range want {
		if string(result[field]) != value {
			t.Errorf("single response field %s lost its JSON representation", field)
		}
	}
	response := `{"fields":["address_id","address_custom_data","address_id"],"results":[` + contact + `,{"address_id":3},{"address_id":9007199254740993}],"total":9007199254740999}`
	service, calls, body = v5LookupFixture(http.MethodPost, "https://example.invalid/modules", nil, `{"address_ids":[17,3]}`, 200, response)
	page, err := service.GetByIDs([]int64{17, 3})
	if err != nil || page == nil || len(page.Results) != 3 || page.Total == nil || page.Total.String() != "9007199254740999" ||
		!reflect.DeepEqual(page.Fields, []string{"address_id", "address_custom_data", "address_id"}) || *calls != 1 || !body.closed {
		t.Fatalf("multiple response = (%v, %v)", page, err)
	}
	for field, value := range want {
		if string(page.Results[0][field]) != value {
			t.Errorf("multiple response field %s lost its JSON representation", field)
		}
	}
	if string(page.Results[1]["address_id"]) != "3" || string(page.Results[2]["address_id"]) != "9007199254740993" {
		t.Fatal("response order or duplicate IDs changed")
	}
	page.Results[0]["address_id"][0] = '8'
	if string(page.Results[2]["address_id"]) != "9007199254740993" || string(result["address_id"]) != "9007199254740993" {
		t.Fatal("independent contact fields share storage")
	}
	service, _, _ = v5LookupFixture(http.MethodGet, "https://example.invalid/modules", url.Values{"address_id": {"17"}}, "", 200, `{}`)
	result, err = service.GetByID(17)
	if err != nil || result == nil || len(result) != 0 {
		t.Fatalf("empty contact object = (%v, %v)", result, err)
	}
}

func TestV5AddressBookLookupEmptyResults(t *testing.T) {
	for _, tc := range []struct {
		response   string
		nilResults bool
		nilFields  bool
		total      string
	}{
		{`{}`, true, true, ""},
		{`{"results":null,"fields":null,"total":null}`, true, true, ""},
		{`{"results":[],"fields":[],"total":0}`, false, false, "0"},
		{`{"results":[],"total":9007199254740993}`, false, true, "9007199254740993"},
	} {
		service, calls, body := v5LookupFixture(http.MethodPost, "https://example.invalid/modules", nil, `{"address_ids":[]}`, 200, tc.response)
		result, err := service.GetByIDs([]int64{})
		if err != nil || result == nil || len(result.Results) != 0 || (result.Results == nil) != tc.nilResults ||
			len(result.Fields) != 0 || (result.Fields == nil) != tc.nilFields || *calls != 1 || !body.closed {
			t.Fatalf("empty result = (%v, %v)", result, err)
		}
		if tc.total == "" {
			if result.Total != nil {
				t.Fatal("missing or null total gained a value")
			}
		} else if result.Total == nil || result.Total.String() != tc.total {
			t.Fatal("explicit total was lost")
		}
	}
}

func TestV5AddressBookLookupErrors(t *testing.T) {
	for _, tc := range []struct {
		method string
		query  url.Values
		body   string
		call   func(*addressbook.V5Service) (bool, error)
	}{
		{http.MethodGet, url.Values{"address_id": {"17"}}, "", func(service *addressbook.V5Service) (bool, error) {
			result, err := service.GetByID(17)
			return result == nil, err
		}},
		{http.MethodPost, nil, `{"address_ids":[17]}`, func(service *addressbook.V5Service) (bool, error) {
			result, err := service.GetByIDs([]int64{17})
			return result == nil, err
		}},
	} {
		t.Run(tc.method, func(t *testing.T) {
			for _, status := range []int{201, 202, 204, 302, 404, 406, 500} {
				response := `{"errors":["synthetic rejection"]}`
				service, calls, body := v5LookupFixture(tc.method, "https://example.invalid/modules", tc.query, tc.body, status, response)
				nilResult, err := tc.call(service)
				var httpError *addressbook.HTTPError
				if !nilResult || !errors.As(err, &httpError) || !errors.Is(err, route4me.InvalidStatusCode) || httpError.StatusCode != status ||
					string(httpError.Body) != response || *calls != 1 || !body.closed {
					t.Fatalf("HTTP %d failure = (%v, %v)", status, nilResult, err)
				}
				if strings.Contains(err.Error(), "synthetic rejection") {
					t.Fatal("HTTP error diagnostic includes response data")
				}
			}
			invalid := []string{"", "{", `{} {}`, `[]`, `17`, `"text"`, `null`}
			if tc.method == http.MethodPost {
				invalid = append(invalid, `{"results":{}}`, `{"results":[17]}`, `{"results":[{},17]}`, `{"fields":[17]}`, `{"total":{}}`)
			}
			for _, response := range invalid {
				service, calls, body := v5LookupFixture(tc.method, "https://example.invalid/modules", tc.query, tc.body, 200, response)
				if nilResult, err := tc.call(service); !nilResult || err == nil || *calls != 1 || !body.closed {
					t.Fatalf("invalid JSON = (%v, %v)", nilResult, err)
				}
			}
			for _, status := range []int{200, 404} {
				service, calls, body := v5LookupFixture(tc.method, "https://example.invalid/modules", tc.query, tc.body, status, "")
				body.Reader = io.MultiReader(strings.NewReader(`{}`), v5DeletionBrokenBody{})
				if nilResult, err := tc.call(service); !nilResult || !errors.Is(err, io.ErrUnexpectedEOF) || *calls != 1 || !body.closed {
					t.Fatalf("read failure = (%v, %v)", nilResult, err)
				}
			}
			service, calls, body := v5LookupFixture(tc.method, "https://example.invalid/modules", tc.query, tc.body, 200, `{}`)
			strictTransport := service.Client.Client.Transport
			failure := errors.New("synthetic lookup transport failure")
			service.Client.Client.Transport = v5DeletionTransport(func(request *http.Request) (*http.Response, error) {
				response, err := strictTransport.RoundTrip(request)
				if err != nil {
					return nil, err
				}
				response.Body.Close()
				return nil, failure
			})
			if nilResult, err := tc.call(service); !nilResult || !errors.Is(err, failure) || *calls != 1 || !body.closed {
				t.Fatalf("transport failure = (%v, %v)", nilResult, err)
			}
		})
	}
}

func ExampleV5Service_GetByID() {
	// A synthetic transport supplies this response. In an application, use
	// addressbook.NewV5Service with your API key and the contact's numeric ID.
	service, _, _ := v5LookupFixture(http.MethodGet, "https://example.invalid/modules",
		url.Values{"address_id": {"101"}}, "", 200, `{"address_id":101,"address_alias":"North Depot"}`)
	contact, err := service.GetByID(101)
	if err != nil {
		fmt.Println("Lookup failed:", err)
		return
	}
	var alias string
	if err := json.Unmarshal(contact["address_alias"], &alias); err != nil {
		fmt.Println("Read alias failed:", err)
		return
	}
	fmt.Printf("%s: %s\n", contact["address_id"], alias)
	// Output: 101: North Depot
}

func ExampleV5Service_GetByIDs() {
	// Only this request is made; the SDK does not fetch additional pages.
	service, _, _ := v5LookupFixture(http.MethodPost, "https://example.invalid/modules", nil,
		`{"address_ids":[101,102]}`, 200, `{"fields":["address_id"],"results":[{"address_id":102},{"address_id":101}],"total":2}`)
	page, err := service.GetByIDs([]int64{101, 102})
	if err != nil {
		fmt.Println("Lookup failed:", err)
		return
	}
	fmt.Println("Returned contacts:", len(page.Results))
	if page.Total != nil {
		fmt.Println("Total:", page.Total.String())
	}
	for _, contact := range page.Results {
		fmt.Println(string(contact["address_id"]))
	}
	// Output:
	// Returned contacts: 2
	// Total: 2
	// 102
	// 101
}
