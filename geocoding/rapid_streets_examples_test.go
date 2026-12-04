package geocoding_test

import (
	"fmt"
	"net/http"
	"time"

	"github.com/route4me/route4me-go-sdk/geocoding"
)

const exampleStreet = `{"zipcode":"00601","street_name":"EXAMPLE STREET"}`

// GetStreetByID uses the rapid service's published path with a trailing slash.
func ExampleRapidService_GetStreetByID() {
	server := geocodingExampleServer(http.MethodGet, "/street_data/42/", nil, "", exampleStreet)
	defer server.Close()
	service := geocoding.NewRapidServiceWithOptions("example-key", time.Second, server.URL)
	street, err := service.GetStreetByID(42)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(street.ZipCode, street.Name)
	// Output: 00601 EXAMPLE STREET
}

func ExampleRapidService_GetStreetsByZipcode() {
	server := geocodingExampleServer(http.MethodGet, "/street_data/zipcode/00601/", nil, "", rapidExampleResponse)
	defer server.Close()
	service := geocoding.NewRapidServiceWithOptions("example-key", time.Second, server.URL)
	printRapidAddresses(service.GetStreetsByZipcode("00601"))
	// Output: 00601 EXAMPLE STREET
}

// GetSingleAddress uses the original SDK path without a trailing slash.
func ExampleRapidService_GetSingleAddress() {
	server := geocodingExampleServer(http.MethodGet, "/street_data/42", nil, "", exampleStreet)
	defer server.Close()
	service := geocoding.NewRapidServiceWithOptions("example-key", time.Second, server.URL)
	street, err := service.GetSingleAddress(42)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(street.ZipCode, street.Name)
	// Output: 00601 EXAMPLE STREET
}

// GetAddressesByZipcode uses the original SDK path without a trailing slash.
func ExampleRapidService_GetAddressesByZipcode() {
	server := geocodingExampleServer(http.MethodGet, "/street_data/zipcode/00601", nil, "", rapidExampleResponse)
	defer server.Close()
	service := geocoding.NewRapidServiceWithOptions("example-key", time.Second, server.URL)
	printRapidAddresses(service.GetAddressesByZipcode("00601"))
	// Output: 00601 EXAMPLE STREET
}
