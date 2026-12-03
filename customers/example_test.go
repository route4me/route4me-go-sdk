package customers_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"time"

	"github.com/route4me/route4me-go-sdk/customers"
)

func customerExampleServer(method, path, requestBody, response string, status int) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != method || r.URL.Path != path || r.URL.Query().Get("api_key") != "example-key" {
			http.Error(w, "unexpected example request", http.StatusBadRequest)
			return
		}
		if requestBody != "" {
			var got, want interface{}
			if json.NewDecoder(r.Body).Decode(&got) != nil || json.Unmarshal([]byte(requestBody), &want) != nil || !reflect.DeepEqual(got, want) {
				http.Error(w, "unexpected example body", http.StatusBadRequest)
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if response != "" {
			fmt.Fprint(w, response)
		}
	}))
}

func ExampleService_Create() {
	// A synthetic server keeps this example offline.
	server := customerExampleServer(http.MethodPost, "/api/v5.0/customers",
		`{"name":"North Fleet","status":1}`, `{"customer_id":"c1","name":"North Fleet","status":1}`, http.StatusCreated)
	defer server.Close()
	service := customers.NewServiceWithOptions("example-key", time.Second, server.URL)
	name, status := "North Fleet", 1
	customer, err := service.Create(&customers.Request{Name: &name, Status: &status})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Printf("%s: %s\n", customer.ID, customer.Name)
	// Output: c1: North Fleet
}

func ExampleService_Get() {
	server := customerExampleServer(http.MethodGet, "/api/v5.0/customers/c1", "",
		`{"customer_id":"c1","name":"North Fleet"}`, http.StatusOK)
	defer server.Close()
	service := customers.NewServiceWithOptions("example-key", time.Second, server.URL)
	customer, err := service.Get("c1")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Printf("%s: %s\n", customer.ID, customer.Name)
	// Output: c1: North Fleet
}

func ExampleService_Update() {
	server := customerExampleServer(http.MethodPut, "/api/v5.0/customers/c1", `{"status":0}`,
		`{"customer_id":"c1","status":0}`, http.StatusOK)
	defer server.Close()
	service := customers.NewServiceWithOptions("example-key", time.Second, server.URL)
	status := 0
	customer, err := service.Update("c1", &customers.Request{Status: &status})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Printf("%s: status=%d\n", customer.ID, customer.Status)
	// Output: c1: status=0
}

func ExampleService_Delete() {
	server := customerExampleServer(http.MethodDelete, "/api/v5.0/customers/c1", `{}`, "", http.StatusNoContent)
	defer server.Close()
	service := customers.NewServiceWithOptions("example-key", time.Second, server.URL)
	if err := service.Delete("c1"); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("deleted")
	// Output: deleted
}

func ExampleService_List() {
	server := customerExampleServer(http.MethodPost, "/api/v5.0/customers/list",
		`{"page":1,"per_page":10,"filters":{"search_query":"North"}}`,
		`{"items":[{"customer_id":"c1","name":"North Fleet"}]}`, http.StatusOK)
	defer server.Close()
	service := customers.NewServiceWithOptions("example-key", time.Second, server.URL)
	page, perPage := 1, 10
	items, err := service.List(&customers.ListQuery{
		Page: &page, PerPage: &perPage, Filters: &customers.Filters{SearchQuery: "North"},
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, customer := range items {
		fmt.Printf("%s: %s\n", customer.ID, customer.Name)
	}
	// Output: c1: North Fleet
}
