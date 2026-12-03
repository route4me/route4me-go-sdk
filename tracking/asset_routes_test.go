package tracking_test

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/tracking"
)

type assetRouteFixture struct {
	host, query string
	status      int
	payload     []byte
	err         error
	calls       int
}

func (f *assetRouteFixture) RoundTrip(r *http.Request) (*http.Response, error) {
	f.calls++
	want := url.Values{"api_key": {"example-key"}, "format": {"json"}, "query": {f.query}}
	if r.Method != http.MethodGet || r.URL.Scheme != "https" || r.URL.Host != f.host || r.URL.Path != "/api/asset/find_route.php" ||
		r.Body != http.NoBody || r.ContentLength != 0 || !reflect.DeepEqual(r.URL.Query(), want) {
		return nil, errors.New("unexpected asset route request")
	}
	if f.err != nil {
		return nil, f.err
	}
	return &http.Response{StatusCode: f.status, Body: io.NopCloser(bytes.NewReader(f.payload))}, nil
}

func TestAssetRouteLookup(t *testing.T) {
	service := tracking.NewAssetService("example-key")
	if service.Client.BaseURL != "https://api.route4me.com" || service.Client.Client.Timeout != route4me.DefaultTimeout {
		t.Fatal("unexpected asset service defaults")
	}
	fixture := &assetRouteFixture{host: "api.route4me.com", query: "asset +/north & west?"}
	service.Client.Client.Transport = fixture
	if got, err := service.FindRoute(""); got != nil || err == nil || fixture.calls != 0 {
		t.Fatal("empty query should fail before sending a request")
	}
	for _, tc := range []struct {
		status int
		body   string
		err    error
	}{
		{200, " { \"demo\" : 9007199254740993 }\n", nil},
		{200, "[]", nil}, {200, "", nil}, {404, "no match\n", route4me.InvalidStatusCode},
	} {
		fixture.status, fixture.payload = tc.status, []byte(tc.body)
		got, err := service.FindRoute(fixture.query)
		if !errors.Is(err, tc.err) || !bytes.Equal(got, fixture.payload) {
			t.Fatalf("status %d: response bytes or error changed", tc.status)
		}
		if len(got) != 0 {
			got[0] ^= 1
			if string(fixture.payload) != tc.body {
				t.Fatal("returned bytes alias the transport fixture")
			}
		}
	}
	if fixture.calls != 4 {
		t.Fatal("unexpected request count")
	}
	service = tracking.NewAssetServiceWithOptions("example-key", 2*time.Second, "https://example.invalid")
	if service.Client.Client.Timeout != 2*time.Second {
		t.Fatal("unexpected custom timeout")
	}
	failure := errors.New("offline failure")
	fixture = &assetRouteFixture{host: "example.invalid", query: "asset", err: failure}
	service.Client.Client.Transport = fixture
	if got, err := service.FindRoute(fixture.query); got != nil || !errors.Is(err, failure) || fixture.calls != 1 {
		t.Fatalf("transport error = %v, %v", got, err)
	}
}

func ExampleAssetService_FindRoute() {
	service := tracking.NewAssetService("example-key")
	service.Client.Client.Transport = &assetRouteFixture{
		host: "api.route4me.com", query: "sample asset", status: http.StatusOK, payload: []byte(`{"example":"route"}`),
	}
	result, err := service.FindRoute("sample asset")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(string(result))
	// Output: {"example":"route"}
}
