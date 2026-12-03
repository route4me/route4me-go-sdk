package route4me

import (
	"net/http"
	"net/url"
	"reflect"
	"testing"
)

func TestRequestQueryOptionalZeroValues(t *testing.T) {
	active, offset := false, 0
	input := &struct {
		Active *bool `http:"active"`
		Offset *int  `http:"offset"`
		Limit  *int  `http:"limit"`
		Legacy bool  `http:"legacy"`
	}{Active: &active, Offset: &offset}
	sendBodyRequest(t, http.MethodGet, input, func(request *http.Request) {
		want := url.Values{"active": {"0"}, "offset": {"0"}, "api_key": {""}, "format": {"json"}}
		if got := request.URL.Query(); !reflect.DeepEqual(got, want) {
			t.Errorf("query = %v, want %v", got, want)
		}
	})
}

func TestRequestFormOptionalZeroValues(t *testing.T) {
	active, offset := false, 0
	input := &struct {
		Active *bool `form:"active"`
		Offset *int  `form:"offset"`
		Limit  *int  `form:"limit"`
		Legacy bool  `form:"legacy"`
	}{Active: &active, Offset: &offset}
	sendBodyRequest(t, http.MethodPost, input, func(request *http.Request) {
		if err := request.ParseMultipartForm(1024); err != nil {
			t.Fatal(err)
		}
		defer request.MultipartForm.RemoveAll()
		want := map[string][]string{"active": {"0"}, "offset": {"0"}}
		if got := request.MultipartForm.Value; !reflect.DeepEqual(got, want) {
			t.Errorf("form = %v, want %v", got, want)
		}
	})
}
