package facilities

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func allKeyBytes() string {
	var data [256]byte
	for i := range data {
		data[i] = byte(i)
	}
	return string(data[:])
}

func TestFacilitiesEncodedQuery(t *testing.T) {
	zero := int64(0)
	search := "depot +&/?雪"
	for _, key := range []string{"plain", " a+/%?#=雪", allKeyBytes()} {
		for _, op := range []string{"get", "list", "type", "types", "create", "update", "delete", "filtered"} {
			service := NewServiceWithOptions(key, 0, "https://facilities.invalid")
			expected := url.Values{"api_key": {key}}
			if op == "filtered" {
				expected.Set("page", "0")
				expected.Set("search_query", search)
			}
			calls := 0
			service.Client.Client.Transport = facilityTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.URL.RawQuery != expected.Encode() {
					t.Fatal("wire query differs from url.Values.Encode")
				}
				if r.Body != nil {
					r.Body.Close()
				}
				body := "{}"
				if op == "delete" {
					body = "[]"
				}
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
			})
			var err error
			if op == "filtered" {
				_, err = service.List(&ListOptions{Page: &zero, SearchQuery: &search})
			} else {
				err = facilityOperation(service, op)
			}
			if err != nil || calls != 1 {
				t.Fatalf("%s: expected one successful request", op)
			}
		}
	}
}

func previousFacilityQuery(apiKey string, query url.Values) string {
	if query == nil {
		query = url.Values{}
	}
	query.Set("api_key", apiKey)
	return query.Encode()
}

var facilityQueryResult string

func BenchmarkFacilityQuery(b *testing.B) {
	for _, workload := range []struct {
		name, key string
		filtered  bool
	}{
		{"plain", "plain", false},
		{"escaped", " a+/%?#=雪", false},
		{"all-bytes", allKeyBytes(), false},
		{"filtered", " a+/%?#=雪", true},
	} {
		for _, version := range []struct {
			name   string
			encode func(string, url.Values) string
		}{
			{"previous", previousFacilityQuery},
			{"current", facilityQuery},
		} {
			b.Run(workload.name+"/"+version.name, func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					var query url.Values
					if workload.filtered {
						query = url.Values{"page": {"0"}, "search_query": {"depot +&/?雪"}}
					}
					facilityQueryResult = version.encode(workload.key, query)
				}
			})
		}
	}
}
