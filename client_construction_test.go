package route4me_test

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

func TestClientConstructionDefaults(t *testing.T) {
	first, second := route4me.NewClient("first-key"), route4me.NewClient("second-key")
	for _, client := range []*route4me.Client{first, second} {
		if client.Client == nil || client.Client == http.DefaultClient || client.BaseURL != route4me.BaseURL || client.Client.Timeout != route4me.DefaultTimeout || client.Client.Transport != nil {
			t.Fatal("constructor defaults changed")
		}
	}
	if first == second || first.Client == second.Client || first.APIKey != "first-key" || second.APIKey != "second-key" {
		t.Fatal("constructed clients are not independent")
	}
	first.APIKey, first.BaseURL, first.Client.Timeout = "changed-key", "https://changed.invalid", time.Second
	first.Client.Transport = constructionBenchmarkTransport{}
	if second.APIKey != "second-key" || second.BaseURL != route4me.BaseURL || second.Client.Timeout != route4me.DefaultTimeout || second.Client.Transport != nil {
		t.Fatal("mutating one client changed another")
	}
}

type constructionGuardTransport struct {
	host, key     string
	calls, closed int
}

type constructionGuardBody struct {
	io.Reader
	owner *constructionGuardTransport
}

func (body constructionGuardBody) Close() error {
	body.owner.closed++
	return nil
}

func (transport *constructionGuardTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	transport.calls++
	if request.Body != nil {
		defer request.Body.Close()
	}
	query := request.URL.Query()
	if request.Method != http.MethodGet || request.URL.Scheme != "https" || request.URL.Host != transport.host || request.URL.Path != "/construction" || request.ContentLength != 0 || len(query) != 2 || len(query["api_key"]) != 1 || query.Get("api_key") != transport.key || len(query["format"]) != 1 || query.Get("format") != "json" {
		return nil, fmt.Errorf("unexpected constructor guard request")
	}
	return &http.Response{
		StatusCode: http.StatusOK, Body: constructionGuardBody{strings.NewReader(constructionResponse), transport}, Request: request,
	}, nil
}

func TestClientConstructionCustomClientReuse(t *testing.T) {
	for _, timeout := range []time.Duration{0, 37 * time.Second} {
		t.Run(timeout.String(), func(t *testing.T) {
			client := route4me.NewClientWithOptions("custom-key", timeout, "https://custom.invalid")
			if client.Client == nil || client.APIKey != "custom-key" || client.BaseURL != "https://custom.invalid" || client.Client.Timeout != timeout || client.Client.Transport != nil {
				t.Fatal("explicit constructor options changed")
			}
			transport := &constructionGuardTransport{host: "custom.invalid", key: "custom-key"}
			httpClient := &http.Client{Timeout: timeout, Transport: transport}
			client.Client = httpClient
			for i := 0; i < 2; i++ {
				body, err := client.DoNoDecode(http.MethodGet, "/construction", nil)
				if err != nil || string(body) != constructionResponse {
					t.Fatalf("call %d: body = %q, error = %v", i+1, body, err)
				}
				if client.Client != httpClient || httpClient.Transport != transport || httpClient.Timeout != timeout || transport.calls != i+1 || transport.closed != i+1 {
					t.Fatal("caller client changed or response body was not closed")
				}
			}
		})
	}
}
