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
			name: "overlapping fields and defaults", baseURL: "https://example.invalid",
			endpoint: "/query?search=first&search=second&api_key=from-url&format=from-url&bad=%zz",
			data: &struct {
				Search string `http:"search"`
				APIKey string `http:"api_key"`
				Format string `http:"format"`
			}{Search: "third & last", APIKey: "from-struct", Format: "from-struct"},
			want: url.Values{"search": {"first", "second", "third & last"}, "api_key": {"from-url", "from-struct"}, "format": {"from-url", "from-struct"}},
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
				want.Add("api_key", "test-key")
				want.Add("format", "json")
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

func TestRequestOptionalNilQuery(t *testing.T) {
	type query struct {
		Limit  int   `http:"limit"`
		Offset *int  `http:"offset"`
		Active *bool `http:"active"`
	}
	zero, inactive := 0, false
	for _, method := range []string{http.MethodGet, http.MethodOptions} {
		for _, endpoint := range []string{
			"/query",
			"/query?tag=one&tag=two&escaped=a%2Bb%26c&empty=&api_key=from-url&format=from-url",
		} {
			for _, tc := range []struct {
				name string
				data interface{}
			}{
				{name: "nil interface"},
				{name: "nil pointer", data: (*query)(nil)},
				{name: "empty query", data: &query{}},
				{name: "explicit zeros", data: &query{Offset: &zero, Active: &inactive}},
			} {
				t.Run(method+endpoint+"/"+tc.name, func(t *testing.T) {
					parsed, err := url.Parse(endpoint)
					if err != nil {
						t.Fatal(err)
					}
					want := parsed.Query()
					if tc.name == "explicit zeros" {
						want.Set("offset", "0")
						want.Set("active", "0")
					}
					want.Add("api_key", "test-key")
					want.Add("format", "json")
					calls := 0
					client := NewClientWithOptions("test-key", DefaultTimeout, "https://example.invalid")
					client.Client.Transport = inspectBodyTransport(func(r *http.Request) {
						calls++
						if r.Method != method || r.URL.Scheme != "https" || r.URL.Host != "example.invalid" || r.URL.Path != "/query" {
							t.Errorf("unexpected request: %s %s", r.Method, r.URL)
						}
						if !reflect.DeepEqual(r.URL.Query(), want) {
							t.Errorf("query = %v, want %v", r.URL.Query(), want)
						}
						if r.Body != http.NoBody || r.ContentLength != 0 || r.Header.Get("Content-Type") != "" {
							t.Error("optional query produced a body or content type")
						}
					})
					if _, err := client.DoNoDecode(method, endpoint, tc.data); err != nil {
						t.Fatal(err)
					}
					if calls != 1 {
						t.Fatalf("transport calls = %d, want 1", calls)
					}
				})
			}
		}
	}
}
