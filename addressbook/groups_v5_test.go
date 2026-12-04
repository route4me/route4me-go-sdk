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

// The transport validates the complete request and never delegates to a network.
func v5GroupFixture(baseURL, method string, query url.Values, payload string, status int, response string) (*addressbook.V5Service, *int, *v5LookupBody) {
	service := addressbook.NewV5Service("example-key")
	if baseURL == "" {
		baseURL = addressbook.V5BaseURL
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
	path := expected.EscapedPath() + "/api/v5.0/address-book/groups"
	contentType := ""
	if method == http.MethodPost {
		path += "/filter/all"
		contentType = "application/json"
	}
	calls := 0
	body := &v5LookupBody{Reader: strings.NewReader(response)}
	service.Client.Client.Transport = v5DeletionTransport(func(request *http.Request) (*http.Response, error) {
		calls++
		if calls != 1 || request.Method != method || request.URL.Scheme != expected.Scheme ||
			request.URL.Host != expected.Host || request.URL.EscapedPath() != path ||
			!reflect.DeepEqual(request.URL.Query(), wantQuery) || request.Header.Get("Content-Type") != contentType {
			return nil, errors.New("unexpected v5 group request")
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
		if request.ContentLength != int64(len(sent)) || strings.TrimSpace(string(sent)) != payload {
			return nil, errors.New("unexpected v5 group body")
		}
		return &http.Response{StatusCode: status, Body: body}, nil
	})
	return service, &calls, body
}

func TestV5AddressBookGroupRequests(t *testing.T) {
	rules := json.RawMessage(`{"condition":"AND","rules":[{"condition":"OR","rules":[{"field":"address_id","operator":"equal","value":9007199254740993},{"value":false},{"value":0},{"value":null}]}],"valid":true}`)
	fields := []string{"address_id", "address_alias", "address_id"}
	order := [][2]string{{"address_alias", "desc"}, {"address_id", "asc"}}
	display := "unrouted"
	request := &addressbook.V5GroupFilterRequest{
		Rules: rules, BoundingBox: &addressbook.BoundingBox{Top: 40.00001, Right: 1.00002},
		Fields: &fields, OrderBy: &order, Display: &display,
	}
	for _, baseURL := range []string{"", "https://example.invalid/custom/modules"} {
		service, calls, body := v5GroupFixture(baseURL, http.MethodGet, nil, "", 200, `{"results":[]}`)
		client := service.Client.Client
		groups, err := service.GetGroups()
		if err != nil || groups == nil || len(groups) != 0 || *calls != 1 || !body.closed {
			t.Fatalf("group list = (%v, %v), calls=%d, closed=%v", groups, err, *calls, body.closed)
		}
		wantTimeout := 3 * time.Second
		if baseURL == "" {
			wantTimeout = route4me.DefaultTimeout
		}
		if service.Client.Client != client || client.Timeout != wantTimeout {
			t.Fatal("group list changed the configured client or timeout")
		}
		payload := `{"rules":` + string(rules) + `,"bounding_box":{"top":40.00001,"left":0,"bottom":0,"right":1.00002},"fields":["address_id","address_alias","address_id"],"order_by":[["address_alias","desc"],["address_id","asc"]]}`
		before, err := json.Marshal(request)
		if err != nil {
			t.Fatal(err)
		}
		service, calls, body = v5GroupFixture(baseURL, http.MethodPost, url.Values{"display": {display}}, payload, 200,
			`{"results":[{"address_id":9007199254740993,"custom":{"flag":false,"value":null}},{"address_id":"17"}],"total":9007199254740995,"fields":["address_id","custom"]}`)
		client = service.Client.Client
		result, err := service.FilterByGroupRules(request)
		if err != nil || result == nil || len(result.Results) != 2 || result.Total == nil || result.Total.String() != "9007199254740995" || *calls != 1 || !body.closed {
			t.Fatalf("filtered contacts = (%v, %v)", result, err)
		}
		if string(result.Results[0]["address_id"]) != "9007199254740993" || string(result.Results[1]["address_id"]) != `"17"` ||
			string(result.Results[0]["custom"]) != `{"flag":false,"value":null}` || !reflect.DeepEqual(result.Fields, []string{"address_id", "custom"}) {
			t.Fatal("contact fields, precision or response order changed")
		}
		after, err := json.Marshal(request)
		if err != nil || string(before) != string(after) || display != "unrouted" || service.Client.Client != client || client.Timeout != wantTimeout {
			t.Fatal("group filter changed its input or the configured client")
		}
	}
}

func TestV5AddressBookGroupOptions(t *testing.T) {
	emptyFields, emptyOrder, empty := []string{}, [][2]string{}, ""
	for _, tc := range []struct {
		name    string
		request *addressbook.V5GroupFilterRequest
		query   url.Values
		payload string
	}{
		{"omitted", &addressbook.V5GroupFilterRequest{Rules: json.RawMessage(`{}`)}, nil, `{"rules":{}}`},
		{"explicit empty", &addressbook.V5GroupFilterRequest{Rules: json.RawMessage(`{}`), Fields: &emptyFields, OrderBy: &emptyOrder, Display: &empty},
			url.Values{"display": {""}}, `{"rules":{},"fields":[],"order_by":[]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, calls, body := v5GroupFixture("", http.MethodPost, tc.query, tc.payload, 200, `{"results":[],"fields":[],"total":0}`)
			result, err := service.FilterByGroupRules(tc.request)
			if err != nil || result == nil || result.Results == nil || len(result.Results) != 0 || result.Fields == nil || len(result.Fields) != 0 ||
				result.Total == nil || result.Total.String() != "0" || *calls != 1 || !body.closed {
				t.Fatalf("empty filter result = (%v, %v)", result, err)
			}
		})
	}
	for _, response := range []string{`{}`, `{"results":null,"fields":null,"total":null}`} {
		service, _, _ := v5GroupFixture("", http.MethodPost, nil, `{"rules":{}}`, 200, response)
		result, err := service.FilterByGroupRules(&addressbook.V5GroupFilterRequest{Rules: json.RawMessage(`{}`)})
		if err != nil || result == nil || result.Results != nil || result.Fields != nil || result.Total != nil {
			t.Fatalf("missing/null contact fields = (%v, %v)", result, err)
		}
	}
}

func TestV5AddressBookGroupResponses(t *testing.T) {
	filter := `{"condition":"AND","rules":[{"condition":"OR","rules":[{"value":9007199254740993},{"value":false}]}],"valid":true}`
	response := `{"results":[{"group_id":"group-2","group_name":"North","group_color":"blue","group_icon":"pin","member_id":9007199254740993,"filter":` + filter + `},{"group_id":"group-1","member_id":"9007199254740995","filter":null}]}`
	service, calls, body := v5GroupFixture("", http.MethodGet, nil, "", 200, response)
	groups, err := service.GetGroups()
	if err != nil || len(groups) != 2 || *calls != 1 || !body.closed {
		t.Fatalf("group response = (%v, %v)", groups, err)
	}
	if groups[0].ID != "group-2" || groups[0].Name != "North" || groups[0].Color != "blue" || groups[0].Icon != "pin" ||
		groups[0].MemberID.String() != "9007199254740993" || string(groups[0].Filter) != filter ||
		groups[1].ID != "group-1" || groups[1].MemberID.String() != "9007199254740995" || string(groups[1].Filter) != "null" {
		t.Fatal("group order, properties, rules or numeric precision changed")
	}
	for _, response := range []string{`{}`, `{"results":null}`, `{"results":[]}`} {
		service, _, _ := v5GroupFixture("", http.MethodGet, nil, "", 200, response)
		groups, err := service.GetGroups()
		if err != nil || len(groups) != 0 || (groups == nil) != (response != `{"results":[]}`) {
			t.Fatalf("empty groups = (%v, %v)", groups, err)
		}
	}
}

func TestV5AddressBookGroupErrors(t *testing.T) {
	for _, tc := range []struct {
		method  string
		payload string
		call    func(*addressbook.V5Service) (bool, error)
	}{
		{http.MethodGet, "", func(s *addressbook.V5Service) (bool, error) {
			result, err := s.GetGroups()
			return result == nil, err
		}},
		{http.MethodPost, `{"rules":{}}`, func(s *addressbook.V5Service) (bool, error) {
			result, err := s.FilterByGroupRules(&addressbook.V5GroupFilterRequest{Rules: json.RawMessage(`{}`)})
			return result == nil, err
		}},
	} {
		t.Run(tc.method, func(t *testing.T) {
			for _, status := range []int{201, 202, 204, 302, 406, 500} {
				response := `{"errors":["synthetic rejection"]}`
				service, calls, body := v5GroupFixture("", tc.method, nil, tc.payload, status, response)
				nilResult, err := tc.call(service)
				var httpError *addressbook.HTTPError
				if !nilResult || !errors.As(err, &httpError) || !errors.Is(err, route4me.InvalidStatusCode) || httpError.StatusCode != status ||
					string(httpError.Body) != response || *calls != 1 || !body.closed || strings.Contains(err.Error(), "synthetic rejection") {
					t.Fatalf("HTTP %d failure = (%v, %v)", status, nilResult, err)
				}
			}
			for _, response := range []string{"", "{", `{} {}`, `[]`, `17`, `null`, `{"results":{}}`, `{"results":[17]}`} {
				service, calls, body := v5GroupFixture("", tc.method, nil, tc.payload, 200, response)
				if nilResult, err := tc.call(service); !nilResult || err == nil || *calls != 1 || !body.closed {
					t.Fatalf("invalid response = (%v, %v)", nilResult, err)
				}
			}
			for _, status := range []int{200, 406} {
				service, calls, body := v5GroupFixture("", tc.method, nil, tc.payload, status, "")
				body.Reader = io.MultiReader(strings.NewReader(`{}`), v5DeletionBrokenBody{})
				if nilResult, err := tc.call(service); !nilResult || !errors.Is(err, io.ErrUnexpectedEOF) || *calls != 1 || !body.closed {
					t.Fatalf("read failure = (%v, %v)", nilResult, err)
				}
			}
			service, _, _ := v5GroupFixture("", tc.method, nil, tc.payload, 200, `{}`)
			failure := errors.New("synthetic group transport failure")
			service.Client.Client.Transport = v5DeletionTransport(func(*http.Request) (*http.Response, error) { return nil, failure })
			if nilResult, err := tc.call(service); !nilResult || !errors.Is(err, failure) {
				t.Fatalf("transport failure = (%v, %v)", nilResult, err)
			}
		})
	}
	for _, rules := range []json.RawMessage{nil, json.RawMessage(``), json.RawMessage(`null`), json.RawMessage(`[]`), json.RawMessage(`17`), json.RawMessage(`{`), json.RawMessage(`{} {}`)} {
		service, calls, _ := v5GroupFixture("", http.MethodPost, nil, "", 200, `{}`)
		if result, err := service.FilterByGroupRules(&addressbook.V5GroupFilterRequest{Rules: rules}); result != nil || err == nil || *calls != 0 {
			t.Fatal("invalid rules reached the transport")
		}
	}
	service, calls, _ := v5GroupFixture("", http.MethodPost, nil, "", 200, `{}`)
	if result, err := service.FilterByGroupRules(nil); result != nil || err == nil || *calls != 0 {
		t.Fatal("nil filter reached the transport")
	}
}

func ExampleV5Service_GetGroups() {
	// The synthetic transport supplies the response without a provider call.
	// For account requests, initialize with addressbook.NewV5Service(apiKey).
	service, _, _ := v5GroupFixture("", http.MethodGet, nil, "", 200,
		`{"results":[{"group_id":"group-1","group_name":"North","member_id":101,"filter":{"condition":"AND","rules":[]}}]}`)
	groups, err := service.GetGroups()
	if err != nil {
		fmt.Println("Group listing failed:", err)
		return
	}
	for _, group := range groups {
		fmt.Println(group.ID, group.Name)
	}
	// Output: group-1 North
}

func ExampleV5Service_FilterByGroupRules() {
	rules := json.RawMessage(`{"condition":"AND","rules":[{"id":"address_alias","field":"address_alias","type":"string","input":"text","operator":"contains","value":"Depot"}],"valid":true}`)
	display := "unrouted"
	service, _, _ := v5GroupFixture("", http.MethodPost, url.Values{"display": {display}}, `{"rules":`+string(rules)+`}`, 200,
		`{"results":[{"address_id":102,"address_alias":"North Depot"}],"fields":null,"total":1}`)
	result, err := service.FilterByGroupRules(&addressbook.V5GroupFilterRequest{Rules: rules, Display: &display})
	if err != nil {
		fmt.Println("Contact filtering failed:", err)
		return
	}
	// These are matching contacts, not group records or an asynchronous job.
	fmt.Println("Matches:", result.Total)
	for _, contact := range result.Results {
		fmt.Println("Address", string(contact["address_id"]))
	}
	// Output:
	// Matches: 1
	// Address 102
}
