package telematics_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"time"

	"github.com/route4me/route4me-go-sdk/telematics"
)

// vendorExampleServer supplies synthetic responses so these examples run offline.
func vendorExampleServer(query url.Values, response string) *httptest.Server {
	query.Set("api_key", "example-key")
	query.Set("format", "json")
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/vendors.php" ||
			!reflect.DeepEqual(r.URL.Query(), query) {
			http.Error(w, "unexpected example request", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, response)
	}))
}

func ExampleTelematicsService_GetVendors() {
	server := vendorExampleServer(url.Values{}, `{"vendors":[{"id":"17","name":"North Fleet"},{"id":"23","name":"South Fleet"}]}`)
	defer server.Close()
	service := telematics.NewTelematicsServiceWithOptions("example-key", time.Second, server.URL)

	vendors, err := service.GetVendors()
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, vendor := range vendors {
		fmt.Printf("%s: %s\n", vendor.ID, vendor.Name)
	}
	// Output:
	// 17: North Fleet
	// 23: South Fleet
}

func ExampleTelematicsService_SearchVendors() {
	server := vendorExampleServer(url.Values{
		"s": {"fleet"}, "feature": {"Satellite"}, "size": {"regional"}, "country": {"GB"},
	}, `{"vendors":[{"id":"17","name":"North Fleet"}]}`)
	defer server.Close()
	service := telematics.NewTelematicsServiceWithOptions("example-key", time.Second, server.URL)

	vendors, err := service.SearchVendors(&telematics.VendorQuery{
		Search:  "fleet",
		Feature: "Satellite",
		Size:    telematics.VendorSizeRegional,
		Country: "GB",
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, vendor := range vendors {
		fmt.Println(vendor.Name)
	}
	// Output: North Fleet
}

func ExampleTelematicsService_GetVendor() {
	server := vendorExampleServer(url.Values{"vendor_id": {"17"}}, `{"vendor":{"id":"17","name":"North Fleet","size":"regional"}}`)
	defer server.Close()
	service := telematics.NewTelematicsServiceWithOptions("example-key", time.Second, server.URL)

	vendor, err := service.GetVendor(17)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Printf("%s: %s (%s)\n", vendor.ID, vendor.Name, vendor.Size)
	// Output: 17: North Fleet (regional)
}

func ExampleTelematicsService_CompareVendors() {
	server := vendorExampleServer(url.Values{"vendors": {"17,23"}}, `{"vendors":[{"id":"17","name":"North Fleet","size":"regional"},{"id":"23","name":"South Fleet","size":"global"}]}`)
	defer server.Close()
	service := telematics.NewTelematicsServiceWithOptions("example-key", time.Second, server.URL)

	vendors, err := service.CompareVendors(17, 23)
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, vendor := range vendors {
		fmt.Printf("%s: %s\n", vendor.Name, vendor.Size)
	}
	// Output:
	// North Fleet: regional
	// South Fleet: global
}

func ExampleTelematicsService_SearchVendors_integrated() {
	server := vendorExampleServer(url.Values{"is_integrated": {"1"}}, `{"vendors":[{"id":"17","name":"North Fleet","is_integrated":"1"}]}`)
	defer server.Close()
	service := telematics.NewTelematicsServiceWithOptions("example-key", time.Second, server.URL)

	vendors, err := service.SearchVendors(&telematics.VendorQuery{Integrated: true})
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, vendor := range vendors {
		fmt.Printf("%s: integrated=%s\n", vendor.Name, vendor.IsIntegrated)
	}
	// Output: North Fleet: integrated=1
}
