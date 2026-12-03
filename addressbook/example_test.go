package addressbook_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/addressbook"
)

// newExampleService supplies synthetic responses for the legacy v4 address book
// endpoint. In an application, use &addressbook.Service{Client:
// route4me.NewClient(apiKey)} instead. These examples do not call a provider.
func newExampleService() (*addressbook.Service, func()) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api.v4/address_book.php" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodGet:
			fmt.Fprint(w, `{"results":[
				{"address_id":101,"address_alias":"North Depot","address_1":"101 Example Street"},
				{"address_id":102,"address_alias":"South Depot","address_1":"102 Example Street"}
			],"total":2}`)
		case http.MethodPost, http.MethodPut:
			var contact addressbook.Contact
			if err := json.NewDecoder(r.Body).Decode(&contact); err != nil {
				http.Error(w, "invalid contact", http.StatusBadRequest)
				return
			}
			if r.Method == http.MethodPost {
				contact.ID = 103
			} else if contact.ID == 0 {
				http.Error(w, "missing address_id", http.StatusBadRequest)
				return
			}
			json.NewEncoder(w).Encode(contact)
		case http.MethodDelete:
			var request struct {
				IDs []string `json:"address_ids"`
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil || len(request.IDs) == 0 {
				http.Error(w, "missing address_ids", http.StatusBadRequest)
				return
			}
			fmt.Fprint(w, `{"status":true}`)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	client := route4me.NewClientWithOptions("example-key", route4me.DefaultTimeout, server.URL)
	client.Client = server.Client()
	return &addressbook.Service{Client: client}, server.Close
}

// Add sends a new contact to POST /api.v4/address_book.php.
func ExampleService_Add() {
	service, closeServer := newExampleService()
	defer closeServer()

	contact, err := service.Add(&addressbook.Contact{
		Alias:     "West Depot",
		Address1:  "103 Example Street",
		CachedLat: 40.7128,
		CachedLng: -74.0060,
	})
	if err != nil {
		fmt.Println("Create contact failed:", err)
		return
	}
	fmt.Printf("Created %d: %s\n", contact.ID, contact.Alias)

	// Output:
	// Created 103: West Depot
}

// Get uses an empty Query to retrieve contacts without optional filters.
// It lists legacy address book contacts, not the separate v5 customers resource.
func ExampleService_Get() {
	service, closeServer := newExampleService()
	defer closeServer()

	contacts, total, err := service.Get(&addressbook.Query{})
	if err != nil {
		fmt.Println("List contacts failed:", err)
		return
	}
	fmt.Printf("Returned %d of %d contacts\n", len(contacts), total)
	for _, contact := range contacts {
		fmt.Printf("%d: %s\n", contact.ID, contact.Alias)
	}

	// Output:
	// Returned 2 of 2 contacts
	// 101: North Depot
	// 102: South Depot
}

// Update includes the contact ID in the payload sent to the v4 endpoint.
func ExampleService_Update() {
	service, closeServer := newExampleService()
	defer closeServer()

	contact, err := service.Update(&addressbook.Contact{
		ID:        101,
		Alias:     "North Depot Receiving",
		Address1:  "101 Example Street",
		CachedLat: 40.7128,
		CachedLng: -74.0060,
	})
	if err != nil {
		fmt.Println("Update contact failed:", err)
		return
	}
	fmt.Printf("Updated %d: %s\n", contact.ID, contact.Alias)

	// Output:
	// Updated 101: North Depot Receiving
}

// Delete removes the explicitly selected contact IDs using the v4 endpoint.
func ExampleService_Delete() {
	service, closeServer := newExampleService()
	defer closeServer()

	deleted, err := service.Delete([]string{"101", "102"})
	if err != nil {
		fmt.Println("Delete contacts failed:", err)
		return
	}
	fmt.Println("Deleted selected contacts:", deleted)

	// Output:
	// Deleted selected contacts: true
}

// This example deletes only the contacts returned on the selected search page.
// Review the selection before deleting contacts in an application.
func ExampleService_Delete_searchedContacts() {
	service, closeServer := newExampleService()
	defer closeServer()

	contacts, total, err := service.Get(&addressbook.Query{Query: "Depot", Limit: 10})
	if err != nil {
		fmt.Println("Search contacts failed:", err)
		return
	}
	if len(contacts) == 0 {
		fmt.Println("No contacts selected")
		return
	}
	ids := make([]string, 0, len(contacts))
	for _, contact := range contacts {
		ids = append(ids, strconv.FormatUint(contact.ID, 10))
	}
	fmt.Printf("Selected %d of %d matching contacts\n", len(ids), total)
	deleted, err := service.Delete(ids)
	if err != nil {
		fmt.Println("Delete contacts failed:", err)
		return
	}
	fmt.Println("Deleted selected contacts:", deleted)

	// Output:
	// Selected 2 of 2 matching contacts
	// Deleted selected contacts: true
}
