package orders_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/orders"
)

type exampleTransport func(*http.Request) (*http.Response, error)

func (transport exampleTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

// newExampleService validates requests and returns synthetic responses entirely
// in memory. In an application, initialize orders.Service.Client with
// route4me.NewClient(apiKey) to use the Route4Me API.
func newExampleService(method string, query url.Values, body, response string) *orders.Service {
	return newExampleServiceAtPath(method, "/api.v4/order.php", query, body, response)
}

func newExampleServiceAtPath(method, path string, query url.Values, body, response string) *orders.Service {
	if query == nil {
		query = url.Values{}
	}
	query.Set("api_key", "example-key")
	query.Set("format", "json")
	client := route4me.NewClientWithOptions("example-key", route4me.DefaultTimeout, "https://example.invalid")
	client.Client.Transport = exampleTransport(func(request *http.Request) (*http.Response, error) {
		if request.Body != nil {
			defer request.Body.Close()
		}
		if request.Method != method || request.URL.Scheme != "https" ||
			request.URL.Host != "example.invalid" || request.URL.Path != path {
			return nil, fmt.Errorf("unexpected order request")
		}
		if !reflect.DeepEqual(request.URL.Query(), query) {
			return nil, fmt.Errorf("unexpected order query")
		}
		var data []byte
		if request.Body != nil {
			var err error
			data, err = io.ReadAll(request.Body)
			if err != nil {
				return nil, err
			}
		}
		if body == "" {
			if len(data) != 0 || request.Header.Get("Content-Type") != "" {
				return nil, fmt.Errorf("unexpected order request body or content type")
			}
		} else {
			if request.Header.Get("Content-Type") != "application/json" {
				return nil, fmt.Errorf("unexpected order content type")
			}
			var got, want interface{}
			gotDecoder := json.NewDecoder(strings.NewReader(string(data)))
			gotDecoder.UseNumber()
			if err := gotDecoder.Decode(&got); err != nil {
				return nil, err
			}
			if err := gotDecoder.Decode(new(interface{})); err != io.EOF {
				return nil, fmt.Errorf("unexpected data after order payload")
			}
			wantDecoder := json.NewDecoder(strings.NewReader(body))
			wantDecoder.UseNumber()
			if err := wantDecoder.Decode(&want); err != nil {
				return nil, err
			}
			if err := wantDecoder.Decode(new(interface{})); err != io.EOF {
				return nil, fmt.Errorf("invalid expected order payload")
			}
			if !reflect.DeepEqual(got, want) {
				return nil, fmt.Errorf("unexpected order payload")
			}
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(response)),
			Request:    request,
		}, nil
	})
	return &orders.Service{Client: client}
}

// Add creates an order with an address and coordinates using the v4 order API.
func ExampleService_Add() {
	service := newExampleService(http.MethodPost, nil,
		`{"address_alias":"North Delivery","address_1":"101 Example Street","cached_lat":40.7128,"cached_lng":-74.006}`,
		`{"order_id":101,"address_alias":"North Delivery","address_1":"101 Example Street"}`)

	order, err := service.Add(&orders.Order{
		AddressAlias:    "North Delivery",
		Address1:        "101 Example Street",
		CachedLatitude:  40.7128,
		CachedLongitude: -74.0060,
	})
	if err != nil {
		fmt.Println("Create order failed:", err)
		return
	}
	fmt.Printf("Created %d: %s\n", order.ID, order.AddressAlias)

	// Output:
	// Created 101: North Delivery
}

// Delete removes explicitly selected order IDs using the v4 order API.
func ExampleService_Delete() {
	service := newExampleService(http.MethodDelete, nil,
		`{"order_ids":[101,102]}`, `{"status":true}`)

	deleted, err := service.Delete([]uint64{101, 102})
	if err != nil {
		fmt.Println("Delete orders failed:", err)
		return
	}
	fmt.Println("Deleted selected orders:", deleted)

	// Output:
	// Deleted selected orders: true
}

// Get retrieves one order by its numeric ID.
func ExampleService_Get() {
	service := newExampleService(http.MethodGet,
		url.Values{"order_id": []string{"101"}}, "",
		`{"order_id":101,"address_alias":"North Delivery","address_1":"101 Example Street"}`)

	order, err := service.Get(101)
	if err != nil {
		fmt.Println("Get order failed:", err)
		return
	}
	fmt.Printf("Order %d: %s\n", order.ID, order.AddressAlias)

	// Output:
	// Order 101: North Delivery
}

// Update identifies the order in the payload and supplies its revised details.
func ExampleService_Update() {
	service := newExampleService(http.MethodPut, nil,
		`{"order_id":101,"address_alias":"North Delivery Revised","address_1":"101 Example Street","cached_lat":40.7128,"cached_lng":-74.006}`,
		`{"order_id":101,"address_alias":"North Delivery Revised","address_1":"101 Example Street"}`)

	order, err := service.Update(&orders.Order{
		ID:              101,
		AddressAlias:    "North Delivery Revised",
		Address1:        "101 Example Street",
		CachedLatitude:  40.7128,
		CachedLongitude: -74.0060,
	})
	if err != nil {
		fmt.Println("Update order failed:", err)
		return
	}
	fmt.Printf("Updated %d: %s\n", order.ID, order.AddressAlias)

	// Output:
	// Updated 101: North Delivery Revised
}

// GetAll retrieves one page of orders with search, status, and date filters.
func ExampleService_GetAll() {
	service := newExampleService(http.MethodGet, url.Values{
		"query":                []string{"Delivery"},
		"limit":                []string{"2"},
		"offset":               []string{"2"},
		"display":              []string{"unrouted"},
		"day_added_YYMMDD":     []string{"2026-12-01"},
		"scheduled_for_YYMMDD": []string{"2026-12-03"},
	}, "", `{"results":[{"order_id":103,"address_alias":"West Delivery"}],"total":3}`)

	page, total, err := service.GetAll(&orders.Query{
		Query:         "Delivery",
		Limit:         2,
		Offset:        2,
		Display:       orders.Unrouted,
		DateInserted:  "2026-12-01",
		DateScheduled: "2026-12-03",
	})
	if err != nil {
		fmt.Println("List orders failed:", err)
		return
	}
	fmt.Printf("Returned %d of %d orders\n", len(page), total)
	for _, order := range page {
		fmt.Printf("%d: %s\n", order.ID, order.AddressAlias)
	}

	// Output:
	// Returned 1 of 3 orders
	// 103: West Delivery
}
