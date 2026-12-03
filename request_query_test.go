package route4me

import (
	"net/http"
	"net/url"
	"reflect"
	"testing"
)

func TestRequestPreservesURLQuery(t *testing.T) {
	input := &struct {
		Search string `http:"search"`
		Limit  int    `http:"limit"`
	}{Search: "new value", Limit: 12}
	for _, tc := range []struct {
		name     string
		baseURL  string
		endpoint string
		data     interface{}
		want     url.Values
	}{
		{
			name: "endpoint only", baseURL: "https://example.invalid", endpoint: "/query?search=old+value&tag=one&tag=two&escaped=a%2Bb%26c&empty=",
			want: url.Values{"search": {"old value"}, "tag": {"one", "two"}, "escaped": {"a+b&c"}, "empty": {""}},
		},
		{
			name: "endpoint and struct", baseURL: "https://example.invalid", endpoint: "/query?search=old&tag=one&tag=two", data: input,
			want: url.Values{"search": {"old", "new value"}, "tag": {"one", "two"}, "limit": {"12"}},
		},
		{
			name: "struct only", baseURL: "https://example.invalid", endpoint: "/query", data: input,
			want: url.Values{"search": {"new value"}, "limit": {"12"}},
		},
		{
			name: "base URL query", baseURL: "https://example.invalid/query?search=base", endpoint: "",
			want: url.Values{"search": {"base"}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := NewClientWithOptions("test-key", DefaultTimeout, tc.baseURL)
			client.Client.Transport = inspectBodyTransport(func(r *http.Request) {
				want := tc.want
				want.Set("api_key", "test-key")
				want.Set("format", "json")
				if got := r.URL.Query(); !reflect.DeepEqual(got, want) {
					t.Errorf("query = %v, want %v", got, want)
				}
			})
			if _, err := client.DoNoDecode(http.MethodGet, tc.endpoint, tc.data); err != nil {
				t.Fatal(err)
			}
		})
	}
}
