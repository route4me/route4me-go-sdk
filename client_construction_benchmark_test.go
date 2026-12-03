package route4me_test

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

const constructionResponse = `{"ready":true}`

// A fresh readable body is returned without delegating to a network transport.
type constructionBenchmarkTransport struct{}

func (constructionBenchmarkTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.Body != nil {
		request.Body.Close()
	}
	return &http.Response{
		StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(constructionResponse)), Request: request,
	}, nil
}

func newConstructionBenchmarkClient() *route4me.Client {
	client := route4me.NewClientWithOptions("example-key", 17*time.Second, "https://example.invalid")
	client.Client.Transport = constructionBenchmarkTransport{}
	return client
}

// Retain each constructor result so allocation work cannot be discarded.
var constructedBenchmarkClient *route4me.Client

func BenchmarkClientConstruction(b *testing.B) {
	for _, tc := range []struct {
		name string
		new  func() *route4me.Client
	}{
		{"Default", func() *route4me.Client { return route4me.NewClient("example-key") }},
		{"CustomOptionsAndTransport", newConstructionBenchmarkClient},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				constructedBenchmarkClient = tc.new()
			}
			b.StopTimer()
			if constructedBenchmarkClient == nil || constructedBenchmarkClient.Client == nil || constructedBenchmarkClient.APIKey != "example-key" {
				b.Fatal("client construction changed")
			}
			b.ReportMetric(1, "clients/op")
			constructedBenchmarkClient = nil
		})
	}
}

// ConstructAndFirstCall includes new client configuration on every operation.
// ReusedClient primes the same client once before timing. Both include SDK
// request/read work and the synthetic transport; neither measures process
// startup, package initialization, connection warming, or provider latency.
func BenchmarkClientSyntheticCall(b *testing.B) {
	for _, tc := range []struct {
		name  string
		fresh bool
	}{
		{"ConstructAndFirstCall", true},
		{"ReusedClient", false},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.StopTimer()
			var client *route4me.Client
			if !tc.fresh {
				client = newConstructionBenchmarkClient()
				body, err := client.DoNoDecode(http.MethodGet, "/construction", nil)
				if err != nil || string(body) != constructionResponse {
					b.Fatalf("untimed first call: body = %q, error = %v", body, err)
				}
			}
			var result []byte
			var err error
			b.ReportAllocs()
			b.SetBytes(int64(len(constructionResponse)))
			b.ResetTimer()
			b.StartTimer()
			for i := 0; i < b.N; i++ {
				if tc.fresh {
					client = newConstructionBenchmarkClient()
				}
				result, err = client.DoNoDecode(http.MethodGet, "/construction", nil)
				if err != nil {
					b.Fatal(err)
				}
			}
			b.StopTimer()
			if string(result) != constructionResponse {
				b.Fatal("synthetic response changed")
			}
			b.ReportMetric(1, "requests/op")
		})
	}
}
