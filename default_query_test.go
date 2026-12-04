package route4me

import (
	"net/http"
	"net/url"
	"testing"
)

func TestDefaultRequestQueryBytes(t *testing.T) {
	// Exercise every byte, including invalid UTF-8, through the same escaping
	// rules as url.Values.Encode. All keys in this test are synthetic inputs.
	var allBytes [256]byte
	for i := range allBytes {
		allBytes[i] = byte(i)
	}
	for _, key := range []string{"", "example-key", "a+b &/%?=#", "é東京", string(allBytes[:])} {
		for _, endpoint := range []string{"/query", "/query?", "/query?tag=one&tag=two&api_key=existing&format=text", "/query?a=%zz&b=x+y"} {
			u, err := url.Parse(endpoint)
			if err != nil {
				t.Fatal(err)
			}
			params := u.Query()
			params.Add("api_key", key)
			params.Add("format", "json")
			want := params.Encode()
			client := NewClientWithOptions(key, DefaultTimeout, "https://example.invalid")
			calls := 0
			client.Client.Transport = inspectBodyTransport(func(r *http.Request) {
				calls++
				if r.URL.RawQuery != want || r.URL.ForceQuery != u.ForceQuery {
					t.Error("raw query or trailing query marker differs from url.Values encoding")
				}
				if r.Body != http.NoBody || r.ContentLength != 0 || r.Header.Get("Content-Type") != "" {
					t.Error("unexpected body or content type on default-only request")
				}
			})
			for _, method := range []string{http.MethodGet, http.MethodOptions, http.MethodPost, http.MethodDelete} {
				if _, err := client.DoNoDecode(method, endpoint, nil); err != nil {
					t.Fatal(err)
				}
			}
			if calls != 4 {
				t.Fatalf("got %d requests, want 4", calls)
			}
		}
	}
}

func BenchmarkDefaultRequestQuery(b *testing.B) {
	endpoint := &url.URL{Path: "/query"}
	for _, tc := range []struct{ name, key string }{
		{"plain", "example-key"}, {"escaped", "example +/%&= 東京"},
	} {
		b.Run(tc.name+"/values", func(b *testing.B) {
			var encoded string
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				params := requestQuery(endpoint, nil)
				params.Add("api_key", tc.key)
				params.Add("format", "json")
				encoded = params.Encode()
			}
			if encoded == "" {
				b.Fatal("missing query")
			}
		})
		b.Run(tc.name+"/default", func(b *testing.B) {
			var encoded string
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				encoded = encodedRequestQuery(endpoint, nil, tc.key)
			}
			if encoded == "" {
				b.Fatal("missing query")
			}
		})
	}
}
