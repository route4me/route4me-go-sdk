package route4me

import (
	"net/http"
	"testing"
)

// BenchmarkHTTPErrorResponse measures one failed GET on a primed client.
// The three methods expose different results. Keep the final result for
// validation, without collecting a history of responses or formatting errors.
func BenchmarkHTTPErrorResponse(b *testing.B) {
	for _, test := range httpErrorCases() {
		for _, method := range []string{"Do", "DoWithHTTPError", "DoNoDecodeWithStatus"} {
			b.Run(test.name+"/"+method, func(b *testing.B) {
				client, calls := test.client()
				client.Client.Timeout = 0
				var out struct{ Value int }
				var err error
				var body []byte
				var status int
				b.ReportAllocs()
				b.SetBytes(int64(len(test.body)))
				if method == "DoNoDecodeWithStatus" {
					_, _, _ = client.DoNoDecodeWithStatus(http.MethodGet, "/example", nil)
					b.ResetTimer()
					for i := 0; i < b.N; i++ {
						body, status, err = client.DoNoDecodeWithStatus(http.MethodGet, "/example", nil)
					}
					b.StopTimer()
					if status != test.status || err != InvalidStatusCode || string(body) != test.body {
						b.Fatal("unexpected raw response")
					}
				} else {
					call := client.Do
					if method == "DoWithHTTPError" {
						call = client.DoWithHTTPError
					}
					_ = call(http.MethodGet, "/example", nil, &out)
					b.ResetTimer()
					for i := 0; i < b.N; i++ {
						err = call(http.MethodGet, "/example", nil, &out)
					}
					b.StopTimer()
					if method == "DoWithHTTPError" {
						failure, ok := err.(*HTTPError)
						if !ok || failure.StatusCode != test.status || string(failure.Body) != test.body {
							b.Fatal("unexpected typed error")
						}
					} else if test.legacyMessage == "" {
						if err != InvalidStatusCode {
							b.Fatal("unexpected legacy status")
						}
					} else if err == nil || err.Error() != test.legacyMessage {
						b.Fatal("unexpected API message")
					}
				}
				if *calls != b.N+1 {
					b.Fatal("unexpected request count")
				}
			})
		}
	}
}
