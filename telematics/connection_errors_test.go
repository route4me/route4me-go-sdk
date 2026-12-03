package telematics

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

func connectionLogResponse(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}
}

func TestConnectionErrorsList(t *testing.T) {
	page, limit := 2, 10
	const record = `{"current_page":2,"data":[{"id":9007199254740993,"user_id":3,"connection_id":4,"type":"sync","http_code":503,"error":"unavailable","is_error":1,"connection":{"id":4,"is_enabled":1}}],"from":11,"last_page":3,"next_page_url":"next","path":"sample-path","per_page":10,"prev_page_url":"previous","to":11,"total":21}`
	service := NewConnectionErrorsServiceWithOptions("sample +&", time.Second, "https://example.invalid")
	if service.Client.Timeout != time.Second {
		t.Fatal("custom timeout not retained")
	}
	calls := 0
	service.Client.Transport = vendorRequestTransport(func(request *http.Request) (*http.Response, error) {
		calls++
		if request.Method != http.MethodGet || request.URL.Host != "example.invalid" || request.URL.Path != "/api/errors" || request.Body != nil {
			t.Fatal("incorrect request method, path, host or body")
		}
		want := url.Values{"api_token": {"sample +&"}, "page": {"2"}, "limit": {"10"}}
		if !reflect.DeepEqual(request.URL.Query(), want) {
			t.Fatal("unexpected query fields or values")
		}
		return connectionLogResponse(http.StatusOK, record), nil
	})
	got, err := service.List(&ConnectionErrorsQuery{Page: &page, Limit: &limit})
	if err != nil || got == nil || len(got.Data) != 1 || calls != 1 {
		t.Fatalf("expected one page and request, error = %v", err)
	}
	item := got.Data[0]
	if item.ID != 9007199254740993 || item.Type != "sync" || item.HTTPCode != 503 || item.Connection == nil || item.Connection.ID.String() != "4" {
		t.Error("incorrect error record")
	}
	if got.CurrentPage != 2 || got.LastPage != 3 || got.PerPage != 10 || got.Total != 21 || got.NextPageURL == nil || *got.NextPageURL != "next" || got.From == nil || *got.From != 11 {
		t.Error("incorrect pagination")
	}
}

func TestConnectionErrorsDefaultsAndFailures(t *testing.T) {
	service := NewConnectionErrorsService("example")
	if service.Client.Timeout != route4me.DefaultTimeout {
		t.Fatal("unexpected default timeout")
	}
	service.Client.Transport = vendorRequestTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "production-api-telematics.route4me.com" || !reflect.DeepEqual(r.URL.Query(), url.Values{"api_token": {"example"}}) {
			t.Fatal("unexpected default host or query")
		}
		return connectionLogResponse(200, `{"current_page":1,"data":[],"from":null,"to":null,"next_page_url":null}`), nil
	})
	got, err := service.List(nil)
	if err != nil || got.Data == nil || len(got.Data) != 0 || got.From != nil || got.To != nil || got.NextPageURL != nil {
		t.Fatal("default empty page did not decode")
	}
	service.Client.Transport = vendorRequestTransport(func(*http.Request) (*http.Response, error) {
		return connectionLogResponse(http.StatusForbidden, "sample refusal"), nil
	})
	got, err = service.List(nil)
	var statusErr *HTTPError
	if got != nil || !errors.Is(err, route4me.InvalidStatusCode) || !errors.As(err, &statusErr) || statusErr.StatusCode != http.StatusForbidden || string(statusErr.Body) != "sample refusal" {
		t.Fatal("unexpected HTTP error")
	}
	service.Client.Transport = vendorRequestTransport(func(*http.Request) (*http.Response, error) {
		return connectionLogResponse(http.StatusOK, "{"), nil
	})
	if got, err := service.List(nil); got != nil || err == nil {
		t.Fatal("expected decoding error")
	}
	want := errors.New("offline failure")
	service.Client.Transport = vendorRequestTransport(func(*http.Request) (*http.Response, error) { return nil, want })
	if got, err := service.List(nil); got != nil || !errors.Is(err, want) || strings.Contains(err.Error(), "example") {
		t.Fatal("unexpected transport diagnostic")
	}
	empty := NewConnectionErrorsService("")
	empty.Client.Transport = vendorRequestTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("empty token reached transport")
		return nil, nil
	})
	if got, err := empty.List(nil); got != nil || err == nil {
		t.Error("expected missing-token error")
	}
}

func ExampleConnectionErrorsService_List() {
	service := NewConnectionErrorsService("sample")
	service.Client.Transport = vendorRequestTransport(func(*http.Request) (*http.Response, error) {
		return connectionLogResponse(200, `{"current_page":1,"data":[{"id":7,"http_code":503}],"total":1}`), nil
	})
	page, err := service.List(nil)
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, entry := range page.Data {
		fmt.Println(entry.ID, entry.HTTPCode)
	}
	// Output: 7 503
}
