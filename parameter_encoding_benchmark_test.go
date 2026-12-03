package route4me_test

import (
	"io"
	"net/http"
	"net/url"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/addressbook"
	"github.com/route4me/route4me-go-sdk/routing"
	"github.com/route4me/route4me-go-sdk/utils"
)

// Consume the serialized request in memory and return a fixed, empty response.
// This includes the client request path without network or server variability.
type parameterBenchmarkTransport struct{}

func (parameterBenchmarkTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Body != nil {
		defer r.Body.Close()
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			return nil, err
		}
	}
	return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
}

func BenchmarkParameterEncoding(b *testing.B) {
	utcOffset := 0
	for _, tc := range []struct {
		name   string
		tag    string
		method string
		input  interface{}
		fields int
	}{
		{"SparseQuery", "http", http.MethodGet, &addressbook.Query{Query: "north & west"}, 1},
		{"DenseQuery", "http", http.MethodGet, &addressbook.Query{
			AddressID: "addr-1,addr-2", Limit: 50, Offset: 100, Start: 1,
			Query: "north & west", Fields: "address_id,address", Display: "all",
		}, 7},
		{"ExplicitZero", "http", http.MethodGet, &routing.HybridOptimizationParameters{
			TargetDateString: "2026-01-01", TimezoneOffsetMinutes: &utcOffset,
		}, 2},
		{"SparseForm", "form", http.MethodPost, &routing.MergeRequest{RouteIDs: "one,two"}, 1},
		{"DenseForm", "form", http.MethodPost, &routing.MergeRequest{
			RouteIDs: "one,two", DepotAddress: "Example depot", RemoveOrigin: true,
			DepotLatitude: 38.25, DepotLongitude: -121.5,
		}, 5},
	} {
		b.Run(tc.name+"/StructToURLValues", func(b *testing.B) {
			b.ReportAllocs()
			var values url.Values
			for i := 0; i < b.N; i++ {
				values = utils.StructToURLValues(tc.tag, tc.input)
			}
			b.StopTimer()
			if len(values) != tc.fields {
				b.Fatalf("got %d encoded fields, want %d", len(values), tc.fields)
			}
		})
		b.Run(tc.name+"/OfflineClient", func(b *testing.B) {
			client := route4me.NewClientWithOptions("example-key", route4me.DefaultTimeout, "https://example.invalid")
			client.Client.Transport = parameterBenchmarkTransport{}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, err := client.DoNoDecode(tc.method, "/parameters", tc.input); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
