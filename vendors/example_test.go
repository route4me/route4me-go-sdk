package vendors_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"time"

	"github.com/route4me/route4me-go-sdk/vendors"
)

func ExampleService_GetAll() {
	// This synthetic directory keeps the example offline.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/v1/vendors" ||
			r.URL.Query().Get("api_key") != "example-key" {
			http.Error(w, "unexpected example request", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"data":[{"id":17,"name":"North Fleet","is_integrated":true,"is_enabled":1,
			"credentials":[{"name":"account_id","is_required":true,"default":null}]}]}`)
	}))
	defer server.Close()
	service := vendors.NewServiceWithOptions("example-key", time.Second, server.URL)

	items, err := service.GetAll()
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, vendor := range items {
		fmt.Printf("%d: %s (integrated=%t, credential fields=%d)\n",
			vendor.ID, vendor.Name, vendor.IsIntegrated, len(vendor.Credentials))
	}
	// Output: 17: North Fleet (integrated=true, credential fields=1)
}
