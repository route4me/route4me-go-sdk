package route4me

import (
	"net/http"
	"net/url"
	"reflect"
	"testing"
)

// Send the same input before and after clearing its optional fields.
func checkOptionalRequests(t *testing.T, method string, input interface{}, clearFields func(), inspect func(*http.Request, bool)) {
	t.Helper()
	client := NewClientWithOptions("", DefaultTimeout, "https://example.invalid")
	calls := 0
	client.Client.Transport = inspectBodyTransport(func(request *http.Request) {
		calls++
		inspect(request, calls == 1)
	})
	for wantCalls := 1; wantCalls <= 2; wantCalls++ {
		if wantCalls == 2 {
			clearFields()
		}
		if _, err := client.DoNoDecode(method, "/body", input); err != nil {
			t.Fatal(err)
		}
		if calls != wantCalls {
			t.Fatalf("after call %d, transport received %d requests", wantCalls, calls)
		}
	}
}

func TestRequestQueryOptionalZeroValues(t *testing.T) {
	active, offset := false, 0
	input := &struct {
		Active *bool  `http:"active"`
		Offset *int   `http:"offset"`
		Limit  *int   `http:"limit"`
		Legacy bool   `http:"legacy"`
		Label  string `http:"label"`
	}{Active: &active, Offset: &offset, Label: "north & west"}
	checkOptionalRequests(t, http.MethodGet, input, func() { input.Active, input.Offset = nil, nil }, func(request *http.Request, present bool) {
		want := url.Values{"api_key": {""}, "format": {"json"}, "label": {"north & west"}}
		if present {
			want.Set("active", "0")
			want.Set("offset", "0")
		}
		if got := request.URL.Query(); !reflect.DeepEqual(got, want) {
			t.Errorf("query = %v, want %v", got, want)
		}
	})
}

func TestRequestFormOptionalZeroValues(t *testing.T) {
	active, offset := false, 0
	input := &struct {
		Active *bool  `form:"active"`
		Offset *int   `form:"offset"`
		Limit  *int   `form:"limit"`
		Legacy bool   `form:"legacy"`
		Label  string `form:"label"`
	}{Active: &active, Offset: &offset, Label: "north & west"}
	checkOptionalRequests(t, http.MethodPost, input, func() { input.Active, input.Offset = nil, nil }, func(request *http.Request, present bool) {
		defer request.Body.Close()
		if err := request.ParseMultipartForm(1024); err != nil {
			t.Fatal(err)
		}
		defer request.MultipartForm.RemoveAll()
		want := url.Values{"label": {"north & west"}}
		if present {
			want.Set("active", "0")
			want.Set("offset", "0")
		}
		if got := url.Values(request.MultipartForm.Value); !reflect.DeepEqual(got, want) {
			t.Errorf("form = %v, want %v", got, want)
		}
		wantQuery := url.Values{"api_key": {""}, "format": {"json"}}
		if got := request.URL.Query(); !reflect.DeepEqual(got, wantQuery) {
			t.Errorf("query = %v, want %v", got, wantQuery)
		}
	})
}
