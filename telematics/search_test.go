package telematics

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSearchVendorsSendsQueryAndReturnsVendors(t *testing.T) {
	tests := []struct {
		name    string
		query   *VendorQuery
		country string
		page    string
	}{
		{"filtered", &VendorQuery{Country: "US", Page: 2}, "US", "2"},
		{"unfiltered", nil, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != vendorsEndpoint {
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
				}
				q := r.URL.Query()
				if q.Get("country") != tt.country || q.Get("page") != tt.page {
					t.Errorf("country = %q, page = %q", q.Get("country"), q.Get("page"))
				}
				io.WriteString(w, `{"vendors":[{"id":"42"}]}`)
			}))
			defer server.Close()

			service := NewTelematicsServiceWithOptions("test", time.Second, server.URL)
			vendors, err := service.SearchVendors(tt.query)
			if err != nil || len(vendors) != 1 || vendors[0].ID != "42" {
				t.Fatalf("SearchVendors returned %v, %v", vendors, err)
			}
		})
	}
}
