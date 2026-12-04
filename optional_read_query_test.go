package route4me_test

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/activity"
	"github.com/route4me/route4me-go-sdk/orders"
	"github.com/route4me/route4me-go-sdk/routing"
)

type optionalQueryTransport func(*http.Request) (*http.Response, error)

func (transport optionalQueryTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

func TestOptionalReadQueries(t *testing.T) {
	for _, service := range []struct {
		name     string
		path     string
		response string
		queries  []interface{}
		filter   url.Values
		call     func(*testing.T, *route4me.Client, interface{})
	}{
		{
			name: "routes", path: "/api.v4/route.php", response: `[{"route_id":"route-1"}]`,
			queries: []interface{}{(*routing.RouteQuery)(nil), &routing.RouteQuery{}, &routing.RouteQuery{Query: "Depot & East", Limit: 2}},
			filter:  url.Values{"query": {"Depot & East"}, "limit": {"2"}},
			call: func(t *testing.T, client *route4me.Client, query interface{}) {
				items, err := (&routing.Service{Client: client}).GetTeamRoutes(query.(*routing.RouteQuery))
				if err != nil || len(items) != 1 || items[0].ID != "route-1" {
					t.Fatalf("GetTeamRoutes = %v, %v", items, err)
				}
			},
		},
		{
			name: "orders", path: "/api.v4/order.php", response: `{"results":[{"order_id":42}],"total":7}`,
			queries: []interface{}{(*orders.Query)(nil), &orders.Query{}, &orders.Query{Query: "Depot & East", Limit: 2}},
			filter:  url.Values{"query": {"Depot & East"}, "limit": {"2"}},
			call: func(t *testing.T, client *route4me.Client, query interface{}) {
				items, total, err := (&orders.Service{Client: client}).GetAll(query.(*orders.Query))
				if err != nil || len(items) != 1 || items[0].ID != 42 || total != 7 {
					t.Fatalf("GetAll = %v, %d, %v", items, total, err)
				}
			},
		},
		{
			name: "activity", path: "/api/get_activities.php", response: `{"results":[{"activity_id":"activity-1"}],"total":1}`,
			queries: []interface{}{(*activity.Query)(nil), &activity.Query{}, &activity.Query{Type: activity.UserMessage, Limit: 2}},
			filter:  url.Values{"activity_type": {"user_message"}, "limit": {"2"}},
			call: func(t *testing.T, client *route4me.Client, query interface{}) {
				items, err := (&activity.Service{Client: client}).Get(query.(*activity.Query))
				if err != nil || len(items) != 1 || items[0].ID != "activity-1" {
					t.Fatalf("Get = %v, %v", items, err)
				}
			},
		},
	} {
		for i, name := range []string{"nil", "empty", "filtered"} {
			t.Run(service.name+"/"+name, func(t *testing.T) {
				want := url.Values{"api_key": {"test-key"}, "format": {"json"}}
				if name == "filtered" {
					for key, values := range service.filter {
						want[key] = values
					}
				}
				calls := 0
				client := route4me.NewClientWithOptions("test-key", route4me.DefaultTimeout, "https://example.invalid")
				client.Client.Transport = optionalQueryTransport(func(request *http.Request) (*http.Response, error) {
					calls++
					if request.Method != http.MethodGet || request.URL.Scheme != "https" || request.URL.Host != "example.invalid" || request.URL.Path != service.path {
						t.Errorf("unexpected request: %s %s", request.Method, request.URL)
					}
					if !reflect.DeepEqual(request.URL.Query(), want) {
						t.Errorf("query = %v, want %v", request.URL.Query(), want)
					}
					if request.Body != http.NoBody || request.ContentLength != 0 || request.Header.Get("Content-Type") != "" {
						t.Error("read query produced a body or content type")
					}
					return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(service.response))}, nil
				})
				service.call(t, client, service.queries[i])
				if calls != 1 {
					t.Fatalf("transport calls = %d, want 1", calls)
				}
			})
		}
	}
}

func TestOptionalReadQueryTransportError(t *testing.T) {
	want := errors.New("synthetic transport failure")
	client := route4me.NewClientWithOptions("test-key", route4me.DefaultTimeout, "https://example.invalid")
	calls := 0
	client.Client.Transport = optionalQueryTransport(func(*http.Request) (*http.Response, error) {
		calls++
		return nil, want
	})
	_, _, err := (&orders.Service{Client: client}).GetAll(nil)
	if !errors.Is(err, want) || calls != 1 {
		t.Fatalf("GetAll(nil) error = %v, calls = %d", err, calls)
	}
}
