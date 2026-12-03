package route4me

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

// BenchmarkReusedClientTransport compares serial and parallel calls on one
// client. The transport creates a new reader over immutable bytes per request.
// Network setup, TLS and connection-pool behavior are outside this benchmark.
func BenchmarkReusedClientTransport(b *testing.B) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		err    error
	}{
		{"Small", http.StatusOK, `{"ready":true}`, nil},
		{"64KiB", http.StatusOK, strings.Repeat("x", 64<<10), nil},
		{"HTTPError", http.StatusServiceUnavailable, "temporarily unavailable", InvalidStatusCode},
	} {
		for _, mode := range []string{"Serial", "Parallel"} {
			b.Run(tc.name+"/"+mode, func(b *testing.B) {
				client := NewClientWithOptions("example-key", 0, "https://example.invalid")
				client.Client.Transport = responseStatusTransport(func(r *http.Request) (*http.Response, error) {
					return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body)), Request: r}, nil
				})
				// Prime the client and check the complete payload outside timing.
				body, status, err := client.DoNoDecodeWithStatus(http.MethodGet, "/sample", nil)
				if string(body) != tc.body || status != tc.status || err != tc.err {
					b.Fatal("unexpected initial response")
				}
				call := func() {
					body, status, err := client.DoNoDecodeWithStatus(http.MethodGet, "/sample", nil)
					if len(body) != len(tc.body) || status != tc.status || err != tc.err {
						b.Error("unexpected response")
					}
				}
				b.ReportAllocs()
				b.SetBytes(int64(len(tc.body)))
				b.ResetTimer()
				if mode == "Parallel" {
					b.RunParallel(func(pb *testing.PB) {
						for pb.Next() {
							call()
						}
					})
				} else {
					for i := 0; i < b.N; i++ {
						call()
					}
				}
			})
		}
	}
}
