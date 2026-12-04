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

	"github.com/route4me/route4me-go-sdk/addressbook"
)

func contactIndexFixture(method, path string, query url.Values, payload string, status int, response string) (*addressbook.V5Service, *int) {
	service := addressbook.NewV5ServiceWithOptions("sample", 0, "https://example.invalid/modules")
	calls := 0
	query.Set("api_key", "sample")
	query.Set("format", "json")
	service.Client.Client.Transport = v5DeletionTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if calls != 1 || r.Method != method || r.URL.Scheme != "https" || r.URL.Host != "example.invalid" ||
			r.URL.Path != "/modules/api/v5.0/address-book/addresses/index/"+path || !reflect.DeepEqual(r.URL.Query(), query) {
			return nil, errors.New("unexpected v5 contact index request")
		}
		if method == http.MethodGet {
			if r.Body != http.NoBody || r.ContentLength != 0 || r.Header.Get("Content-Type") != "" {
				return nil, errors.New("unexpected GET body")
			}
		} else {
			defer r.Body.Close()
			data, err := io.ReadAll(r.Body)
			if err != nil || r.Header.Get("Content-Type") != "application/json" || strings.TrimSpace(string(data)) != payload {
				return nil, errors.New("unexpected contact index payload")
			}
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(response))}, nil
	})
	return service, &calls
}

func TestV5AddressBookContactIndex(t *testing.T) {
	zero, two := 0, 2
	text, fields, display := "North & West + East", "address_id,address_alias", "unrouted"
	listQuery := &addressbook.V5ListQuery{Fields: &fields, Display: &display, Query: &text, Limit: &two, Offset: &zero}
	pageQuery := &addressbook.V5PageQuery{Fields: &fields, Display: &display, Query: &text, Page: &two, PerPage: &zero}
	names := []string{"address_alias", "address_id", "address_alias"}
	sort := [][2]string{{"address_alias", "asc"}, {"address_id", "desc"}}
	filter := json.RawMessage(`{"is_assigned":false,"assigned_member_id":9007199254740993,"selected_areas":[]}`)
	selection := addressbook.V5ContactSelection{Fields: &names, Filter: filter, OrderBy: &sort}
	listBody := &addressbook.V5ListRequest{V5ContactSelection: selection, Limit: &two, Offset: &zero}
	pageBody := &addressbook.V5PageRequest{V5ContactSelection: selection, Page: &two, PerPage: &zero}
	emptyFields := []string{}
	const base = `{"fields":["address_alias","address_id","address_alias"],"filter":{"is_assigned":false,"assigned_member_id":9007199254740993,"selected_areas":[]},"order_by":[["address_alias","asc"],["address_id","desc"]]`
	for _, tc := range []struct {
		name    string
		method  string
		path    string
		query   url.Values
		payload string
		call    func(*addressbook.V5Service) (*addressbook.V5ContactPage, error)
	}{
		{"list", "GET", "all", url.Values{"fields": {fields}, "query": {text}, "display": {display}, "limit": {"2"}, "offset": {"0"}}, "",
			func(s *addressbook.V5Service) (*addressbook.V5ContactPage, error) { return s.List(listQuery) }},
		{"list nil", "GET", "all", url.Values{}, "",
			func(s *addressbook.V5Service) (*addressbook.V5ContactPage, error) { return s.List(nil) }},
		{"filtered list", "POST", "all", url.Values{}, base + `,"limit":2,"offset":0}`,
			func(s *addressbook.V5Service) (*addressbook.V5ContactPage, error) { return s.ListByFilter(listBody) }},
		{"filtered list nil", "POST", "all", url.Values{}, "{}",
			func(s *addressbook.V5Service) (*addressbook.V5ContactPage, error) { return s.ListByFilter(nil) }},
		{"page", "GET", "pagination", url.Values{"fields": {fields}, "query": {text}, "display": {display}, "page": {"2"}, "per_page": {"0"}}, "",
			func(s *addressbook.V5Service) (*addressbook.V5ContactPage, error) { return s.ListPage(pageQuery) }},
		{"page nil", "GET", "pagination", url.Values{}, "",
			func(s *addressbook.V5Service) (*addressbook.V5ContactPage, error) { return s.ListPage(nil) }},
		{"filtered page", "POST", "pagination", url.Values{}, base + `,"page":2,"per_page":0}`,
			func(s *addressbook.V5Service) (*addressbook.V5ContactPage, error) {
				return s.ListPageByFilter(pageBody)
			}},
		{"filtered page nil", "POST", "pagination", url.Values{}, "{}",
			func(s *addressbook.V5Service) (*addressbook.V5ContactPage, error) { return s.ListPageByFilter(nil) }},
		{"empty fields", "POST", "all", url.Values{}, `{"fields":[]}`,
			func(s *addressbook.V5Service) (*addressbook.V5ContactPage, error) {
				return s.ListByFilter(&addressbook.V5ListRequest{V5ContactSelection: addressbook.V5ContactSelection{Fields: &emptyFields}})
			}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			response := `{"results":[{"address_id":9007199254740993,"extra":{"a":null}},{"address_id":42}],"fields":["address_alias","address_id"],"total":9007199254740995`
			if tc.path == "pagination" {
				response += `,"current_page":2,"last_page":3,"per_page":0`
			}
			service, calls := contactIndexFixture(tc.method, tc.path, tc.query, tc.payload, 200, response+"}")
			page, err := tc.call(service)
			if err != nil || page == nil || len(page.Results) != 2 || page.Total == nil || page.Total.String() != "9007199254740995" || *calls != 1 {
				t.Fatalf("contact index = %+v, %v, calls %d", page, err, *calls)
			}
			if string(page.Results[0]["address_id"]) != "9007199254740993" || string(page.Results[1]["address_id"]) != "42" ||
				string(page.Results[0]["extra"]) != `{"a":null}` || !reflect.DeepEqual(page.Fields, []string{"address_alias", "address_id"}) {
				t.Fatal("contact fields or result order changed")
			}
			if tc.path == "pagination" {
				if page.CurrentPage == nil || page.CurrentPage.String() != "2" || page.LastPage == nil || page.LastPage.String() != "3" ||
					page.PerPage == nil || page.PerPage.String() != "0" {
					t.Fatal("pagination metadata changed")
				}
			} else if page.CurrentPage != nil || page.LastPage != nil || page.PerPage != nil {
				t.Fatal("missing metadata was populated")
			}
		})
	}
}

func TestV5AddressBookContactIndexErrors(t *testing.T) {
	for _, body := range []string{"", "{", "[]", "null", "{} {}", `{"results":[17]}`} {
		service, _ := contactIndexFixture("GET", "pagination", url.Values{}, "", 200, body)
		if page, err := service.ListPage(nil); page != nil || err == nil {
			t.Fatalf("invalid page = %v, %v", page, err)
		}
	}
	service, calls := contactIndexFixture("POST", "all", url.Values{}, "{}", 422, "example error")
	page, err := service.ListByFilter(nil)
	var httpErr *addressbook.HTTPError
	if page != nil || !errors.As(err, &httpErr) || httpErr.StatusCode != 422 || string(httpErr.Body) != "example error" || *calls != 1 {
		t.Fatalf("HTTP error = %v, %v", page, err)
	}
	service, calls = contactIndexFixture("POST", "pagination", url.Values{}, "", 200, "{}")
	if page, err := service.ListPageByFilter(&addressbook.V5PageRequest{V5ContactSelection: addressbook.V5ContactSelection{Filter: json.RawMessage("{")}}); page != nil || err == nil || *calls != 0 {
		t.Fatal("invalid filter reached the transport")
	}
}

func ExampleV5Service_ListPage() {
	pageNumber, perPage := 2, 1
	service, _ := contactIndexFixture("GET", "pagination", url.Values{"page": {"2"}, "per_page": {"1"}}, "", 200,
		`{"results":[{"address_id":102}],"current_page":2,"last_page":3,"per_page":1,"total":3}`)
	page, err := service.ListPage(&addressbook.V5PageQuery{Page: &pageNumber, PerPage: &perPage})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("Page", page.CurrentPage, "of", page.LastPage)
	for _, contact := range page.Results {
		fmt.Println("Address", string(contact["address_id"]))
	}
	// Output:
	// Page 2 of 3
	// Address 102
}

func ExampleV5Service_ListByFilter() {
	service, _ := contactIndexFixture("POST", "all", url.Values{}, `{"filter":{"display":"routed"},"limit":1}`, 200,
		`{"results":[{"address_id":103}],"total":5}`)
	limit := 1
	page, err := service.ListByFilter(&addressbook.V5ListRequest{
		V5ContactSelection: addressbook.V5ContactSelection{Filter: json.RawMessage(`{"display":"routed"}`)},
		Limit:              &limit,
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("Matches:", page.Total)
	for _, contact := range page.Results {
		fmt.Println("Address", string(contact["address_id"]))
	}
	// Output:
	// Matches: 5
	// Address 103
}
