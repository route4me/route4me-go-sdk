package routing

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/route4me/route4me-go-sdk"
)

type routeListBenchmarkTransport struct{}

func (routeListBenchmarkTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r.Body.Close()
	return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody, Request: r}, nil
}

// Compare the former shallow copy with the read-only pointer conversion during
// a complete request build. No response decoding or network I/O is timed.
func BenchmarkRouteListRequestBuild(b *testing.B) {
	text, limit := "north + west", uint64(100)
	for _, tc := range []struct {
		name  string
		query *RouteListQuery
	}{
		{"Empty", &RouteListQuery{}},
		{"WithFilters", &RouteListQuery{Query: &text, Limit: &limit, Filters: RouteListFilters{"route_id": json.RawMessage(`["a","b"]`)}}},
	} {
		for _, impl := range []struct {
			name  string
			build func(*RouteListQuery) *routeListRequest
		}{
			{"Copy", func(q *RouteListQuery) *routeListRequest {
				copied := routeListRequest(*q)
				return &copied
			}},
			{"Current", newRouteListRequest},
		} {
			b.Run(tc.name+"/"+impl.name, func(b *testing.B) {
				client := route4me.NewClientWithOptions("example", 0, "https://example.invalid")
				client.Client.Transport = routeListBenchmarkTransport{}
				b.ReportAllocs()
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					if _, err := client.DoNoDecode(http.MethodPost, "/api/v5.0/routes/list", impl.build(tc.query)); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
