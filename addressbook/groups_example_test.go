package addressbook_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/addressbook"
)

// groupFixture validates requests and supplies synthetic responses entirely in
// memory. In an application, initialize Service.Client with
// route4me.NewClient(apiKey). No example below contacts a provider.
type groupFixture struct {
	method, body, response string
	query                  url.Values
	status, calls          int
	transportErr           error
}

func newGroupFixture(method string, query url.Values, body, response string) (*addressbook.Service, *groupFixture) {
	fixture := &groupFixture{method: method, query: query, body: body, response: response, status: http.StatusOK}
	client := route4me.NewClientWithOptions("example-key", route4me.DefaultTimeout, "https://example.invalid")
	client.Client = &http.Client{Transport: fixture}
	return &addressbook.Service{Client: client}, fixture
}

func (f *groupFixture) RoundTrip(request *http.Request) (*http.Response, error) {
	f.calls++
	if request.Method != f.method || request.URL.Scheme != "https" || request.URL.Host != "example.invalid" || request.URL.Path != "/api.v4/address_book_group.php" {
		return nil, fmt.Errorf("unexpected request: %s %s", request.Method, request.URL.Path)
	}
	query := request.URL.Query()
	if query.Get("api_key") != "example-key" || query.Get("format") != "json" {
		return nil, fmt.Errorf("missing client query parameters")
	}
	query.Del("api_key")
	query.Del("format")
	if query.Encode() != f.query.Encode() {
		return nil, fmt.Errorf("unexpected group query: %s", query.Encode())
	}
	var body []byte
	if request.Body != nil {
		defer request.Body.Close()
		var err error
		body, err = io.ReadAll(request.Body)
		if err != nil {
			return nil, err
		}
	}
	if f.body == "" {
		if len(body) != 0 || request.Header.Get("Content-Type") != "" {
			return nil, fmt.Errorf("GET unexpectedly sent a body or content type")
		}
	} else {
		if request.Header.Get("Content-Type") != "application/json" {
			return nil, fmt.Errorf("expected JSON content type")
		}
		var got, want interface{}
		if err := json.Unmarshal(body, &got); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(f.body), &want); err != nil {
			return nil, err
		}
		if !reflect.DeepEqual(got, want) {
			return nil, fmt.Errorf("unexpected group body: %s", body)
		}
	}
	if f.transportErr != nil {
		return nil, f.transportErr
	}
	return &http.Response{
		StatusCode: f.status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(f.response)),
		Request:    request,
	}, nil
}

// AddGroup creates a group whose rules select contacts by address.
func ExampleService_AddGroup() {
	service, _ := newGroupFixture(http.MethodPost, nil,
		`{"group_name":"North depots","group_color":"92e1c0","filter":{"condition":"AND","rules":[{"id":"address_1","field":"address_1","operator":"contains","value":"North"}]}}`,
		`{"group_id":"group-1","group_name":"North depots","group_color":"92e1c0","member_id":1,"group_icon":null}`)
	group, err := service.AddGroup(&addressbook.Group{
		Name:  "North depots",
		Color: "92e1c0",
		Filter: &addressbook.GroupFilter{
			Condition: "AND",
			Rules: []addressbook.GroupRule{
				{ID: "address_1", Field: "address_1", Operator: "contains", Value: "North"},
			},
		},
	})
	if err != nil {
		fmt.Println("Create group failed:", err)
		return
	}
	fmt.Printf("Created %s: %s\n", group.ID, group.Name)

	// Output:
	// Created group-1: North depots
}

// GetGroup sends the group ID in the query and decodes one group object.
func ExampleService_GetGroup() {
	service, _ := newGroupFixture(http.MethodGet, url.Values{"group_id": []string{"group-1"}}, "",
		`{"group_id":"group-1","group_name":"North depots","member_id":1,"filter":{"condition":"AND","rules":[{"field":"address_1","operator":"contains","value":"North"}]}}`)
	group, err := service.GetGroup("group-1")
	if err != nil {
		fmt.Println("Get group failed:", err)
		return
	}
	fmt.Printf("%s: %s (%s)\n", group.ID, group.Name, group.Filter.Condition)

	// Output:
	// group-1: North depots (AND)
}

// GetGroups uses offset and limit pagination and decodes an array of groups.
func ExampleService_GetGroups() {
	service, _ := newGroupFixture(http.MethodGet, url.Values{"limit": []string{"2"}, "offset": []string{"1"}}, "",
		`[{"group_id":"group-2","group_name":"South depots","member_id":1}]`)
	groups, err := service.GetGroups(&addressbook.GroupQuery{Limit: 2, Offset: 1})
	if err != nil {
		fmt.Println("List groups failed:", err)
		return
	}
	for _, group := range groups {
		fmt.Printf("%s: %s\n", group.ID, group.Name)
	}

	// Output:
	// group-2: South depots
}

// UpdateGroup sends the group ID and changed properties in the JSON body.
func ExampleService_UpdateGroup() {
	service, _ := newGroupFixture(http.MethodPut, nil,
		`{"group_id":"group-1","group_color":"cd74e6"}`,
		`{"group_id":"group-1","group_name":"North depots","group_color":"cd74e6","member_id":1}`)
	group, err := service.UpdateGroup(&addressbook.Group{ID: "group-1", Color: "cd74e6"})
	if err != nil {
		fmt.Println("Update group failed:", err)
		return
	}
	fmt.Printf("%s color: %s\n", group.ID, group.Color)

	// Output:
	// group-1 color: cd74e6
}

// DeleteGroup sends the group ID in a DELETE body and returns the API status.
func ExampleService_DeleteGroup() {
	service, _ := newGroupFixture(http.MethodDelete, nil, `{"group_id":"group-1"}`, `{"status":true}`)
	deleted, err := service.DeleteGroup("group-1")
	if err != nil {
		fmt.Println("Delete group failed:", err)
		return
	}
	fmt.Println("Deleted:", deleted)

	// Output:
	// Deleted: true
}
