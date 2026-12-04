package facilities_test

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/route4me/route4me-go-sdk/facilities"
)

type exampleTransport func(*http.Request) (*http.Response, error)

func (f exampleTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Every example replaces transport; no request can reach a provider. The dummy
// key and responses are synthetic, including for the update/delete examples.
func exampleService(method, path, query, body, response string) *facilities.Service {
	s := facilities.NewServiceWithOptions("example-key", time.Second, "https://facilities.invalid/modules")
	calls := 0
	s.Client.Client.Transport = exampleTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if calls != 1 || r.Method != method || r.URL.Scheme != "https" || r.URL.Host != "facilities.invalid" || r.URL.EscapedPath() != "/modules/api/v5.0/facilities"+path || r.URL.RawQuery != query || r.Header.Get("Accept") != "application/json" || r.Header.Get("Authorization") != "" {
			panic("unexpected synthetic request")
		}
		if body == "" {
			if r.Body != nil || r.Header.Get("Content-Type") != "" {
				panic("unexpected request body")
			}
		} else {
			if r.Body == nil || r.Header.Get("Content-Type") != "application/json" {
				panic("missing JSON body")
			}
			data, err := io.ReadAll(r.Body)
			if err != nil || string(data) != body {
				panic("unexpected JSON body")
			}
		}
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(response)), Request: r}, nil
	})
	return s
}

func ExampleService_Create() {
	alias, address := "North depot", "123 Example St"
	const body = `{"facility_alias":"North depot","address":"123 Example St"}`
	s := exampleService("POST", "", "api_key=example-key", body, `{"facility_id":"example-facility","facility_alias":"North depot"}`)
	facility, err := s.Create(&facilities.CreateRequest{Alias: &alias, Address: &address})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(facility.ID)
	// Output: example-facility
}

func ExampleService_Get() {
	s := exampleService("GET", "/example-facility", "api_key=example-key", "", `{"facility_id":"example-facility","facility_alias":"Synthetic depot"}`)
	facility, err := s.Get("example-facility")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(facility.ID, *facility.Alias)
	// Output: example-facility Synthetic depot
}

func ExampleService_List() {
	s := exampleService("GET", "", "api_key=example-key&page=1&per_page=5", "", `{"data":[{"facility_id":"example-facility"}],"current_page":1,"total":1}`)
	pageNumber, perPage := int64(1), int64(5)
	page, err := s.List(&facilities.ListOptions{Page: &pageNumber, PerPage: &perPage})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(len(page.Data), page.CurrentPage, page.Total)
	// Output: 1 1 1
}

func ExampleService_GetType() {
	s := exampleService("GET", "/types/1", "api_key=example-key", "", `{"facility_type_id":1,"facility_type_alias":"Synthetic type"}`)
	kind, err := s.GetType(1)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(kind.ID, *kind.Alias)
	// Output: 1 Synthetic type
}

func ExampleService_ListTypes() {
	s := exampleService("GET", "/types", "api_key=example-key", "", `{"data":[{"facility_type_id":1},{"facility_type_id":2}]}`)
	kinds, err := s.ListTypes()
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(len(kinds.Data))
	// Output: 2
}

func ExampleService_Update() {
	s := exampleService("PUT", "/example-facility", "api_key=example-key", `{"facility_alias":"Synthetic replacement"}`, `{"facility_id":"example-facility","facility_alias":"Synthetic replacement"}`)
	alias := "Synthetic replacement"
	facility, err := s.Update("example-facility", &facilities.UpdateRequest{Alias: &alias})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(*facility.Alias)
	// Output: Synthetic replacement
}

func ExampleService_Delete() {
	s := exampleService("DELETE", "/example-facility", "api_key=example-key", "", `[]`)
	deleted, err := s.Delete("example-facility")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("Echoed facilities:", len(deleted))
	// Output: Echoed facilities: 0
}
