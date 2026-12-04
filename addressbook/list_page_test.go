package addressbook_test

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/addressbook"
)

type contactPageTransport struct {
	query    url.Values
	response string
	calls    int
}

func (fixture *contactPageTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	fixture.calls++
	if fixture.calls != 1 || r.Method != http.MethodGet || r.URL.Scheme != "https" ||
		r.URL.Host != "example.invalid" || r.URL.Path != "/api.v4/address_book.php" ||
		r.Body != http.NoBody || r.ContentLength != 0 || r.Header.Get("Content-Type") != "" ||
		!reflect.DeepEqual(r.URL.Query(), fixture.query) {
		return nil, fmt.Errorf("unexpected contact page request")
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(fixture.response))}, nil
}

func contactPageService(params url.Values, response string) (*addressbook.Service, *contactPageTransport) {
	params.Set("api_key", "example-key")
	params.Set("format", "json")
	fixture := &contactPageTransport{query: params, response: response}
	client := route4me.NewClientWithOptions("example-key", 0, "https://example.invalid")
	client.Client.Transport = fixture
	return &addressbook.Service{Client: client}, fixture
}

func ExampleService_Get_searchPage() {
	service, _ := contactPageService(url.Values{"query": {"Depot"}, "limit": {"1"}, "offset": {"1"}},
		`{"results":[{"address_id":102,"address_alias":"South Depot"}],"total":2}`)
	contacts, total, err := service.Get(&addressbook.Query{Query: "Depot", Limit: 1, Offset: 1})
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, contact := range contacts {
		fmt.Println(contact.ID, contact.Alias)
	}
	fmt.Println("Matching contacts:", total)
	// Output:
	// 102 South Depot
	// Matching contacts: 2
}

func TestAddressBookListPage(t *testing.T) {
	for _, tc := range []struct {
		name  string
		query *addressbook.Query
		want  url.Values
	}{
		{"first page", &addressbook.Query{Limit: 2}, url.Values{"limit": {"2"}}},
		{"later page", &addressbook.Query{Limit: 2, Offset: 4}, url.Values{"limit": {"2"}, "offset": {"4"}}},
		{"search", &addressbook.Query{Query: "Depot + East & West"}, url.Values{"query": {"Depot + East & West"}}},
		{"search page", &addressbook.Query{Query: "Depot + East & West", Limit: 2, Offset: 4},
			url.Values{"query": {"Depot + East & West"}, "limit": {"2"}, "offset": {"4"}}},
		{"IDs with page", &addressbook.Query{AddressID: "101,9007199254740993", Limit: 2, Offset: 1},
			url.Values{"address_id": {"101,9007199254740993"}, "limit": {"2"}, "offset": {"1"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const page = `{"results":[{"address_id":9007199254740993,"address_alias":"Depot"}],"total":8}`
			service, fixture := contactPageService(tc.want, page)
			before := *tc.query
			contacts, total, err := service.Get(tc.query)
			if err != nil || total != 8 || len(contacts) != 1 || contacts[0].ID != 9007199254740993 || contacts[0].Alias != "Depot" {
				t.Fatalf("Get returned %v, total %d, error %v", contacts, total, err)
			}
			if *tc.query != before || fixture.calls != 1 {
				t.Fatal("expected one request with unchanged query options")
			}
		})
	}
	t.Run("empty page", func(t *testing.T) {
		service, fixture := contactPageService(url.Values{"offset": {"12"}}, `{"results":[],"total":8}`)
		contacts, total, err := service.Get(&addressbook.Query{Offset: 12})
		if err != nil || contacts == nil || len(contacts) != 0 || total != 8 || fixture.calls != 1 {
			t.Fatalf("empty page = %v, total %d, error %v, calls %d", contacts, total, err, fixture.calls)
		}
	})
}
