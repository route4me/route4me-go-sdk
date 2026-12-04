package addressbook_test

import (
	"encoding/json"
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
	"github.com/route4me/route4me-go-sdk/addressbook"
)

// clusteringFixture handles exactly one request in memory. The default host
// is verified without ever delegating to a provider or network transport.
func clusteringFixture(baseURL, method string, query url.Values, wantBody string, status int, response string) (*addressbook.V5Service, *v5LookupBody, *int) {
	var service *addressbook.V5Service
	if baseURL == "" {
		service = addressbook.NewV5Service("example-key")
		baseURL = "https://wh.route4me.com/modules"
	} else {
		service = addressbook.NewV5ServiceWithOptions("example-key", 3*time.Second, baseURL)
	}
	wantURL, err := url.Parse(baseURL + "/api/v5.0/address-book/addresses/index/clustering")
	if err != nil {
		panic(err)
	}
	wantQuery := url.Values{"api_key": {"example-key"}, "format": {"json"}}
	for key, values := range query {
		wantQuery[key] = append([]string(nil), values...)
	}
	body := &v5LookupBody{Reader: strings.NewReader(response)}
	calls := 0
	service.Client.Client.Transport = v5DeletionTransport(func(request *http.Request) (*http.Response, error) {
		calls++
		if calls != 1 || request.Method != method || request.URL.Scheme != wantURL.Scheme || request.URL.Host != wantURL.Host ||
			request.URL.EscapedPath() != wantURL.EscapedPath() || !reflect.DeepEqual(request.URL.Query(), wantQuery) {
			return nil, errors.New("unexpected address-book clustering request")
		}
		if method == http.MethodGet {
			if request.Body != http.NoBody || request.ContentLength != 0 || request.Header.Get("Content-Type") != "" {
				return nil, errors.New("unexpected clustering GET body")
			}
		} else {
			if request.Body == nil || request.Header.Get("Content-Type") != "application/json" {
				return nil, errors.New("missing clustering JSON body")
			}
			defer request.Body.Close()
			sent, err := io.ReadAll(request.Body)
			if err != nil || strings.TrimSpace(string(sent)) != wantBody || request.ContentLength != int64(len(sent)) {
				return nil, errors.New("unexpected clustering JSON payload")
			}
		}
		return &http.Response{StatusCode: status, Body: body}, nil
	})
	return service, body, &calls
}

func TestV5AddressBookClustersRequests(t *testing.T) {
	empty, display, text := "", "routed", "North + East & West"
	for _, baseURL := range []string{"", "https://example.invalid/custom/modules"} {
		for _, tc := range []struct {
			query *addressbook.V5ClusteringQuery
			want  url.Values
		}{
			{nil, nil},
			{&addressbook.V5ClusteringQuery{}, nil},
			{&addressbook.V5ClusteringQuery{Display: &empty, Query: &empty}, url.Values{"display": {""}, "query": {""}}},
			{&addressbook.V5ClusteringQuery{Display: &display, Query: &text}, url.Values{"display": {"routed"}, "query": {text}}},
		} {
			service, body, calls := clusteringFixture(baseURL, http.MethodGet, tc.want, "", 200, `{"clusters":[],"total":0}`)
			client := service.Client.Client
			result, err := service.GetClusters(tc.query)
			if err != nil || result == nil || result.Clusters == nil || len(result.Clusters) != 0 || result.Total == nil || result.Total.String() != "0" || *calls != 1 || !body.closed {
				t.Fatalf("GET clusters = (%v, %v)", result, err)
			}
			wantTimeout := 3 * time.Second
			if baseURL == "" {
				wantTimeout = route4me.DefaultTimeout
			}
			if client != service.Client.Client || client.Timeout != wantTimeout || empty != "" || display != "routed" || text != "North + East & West" {
				t.Fatal("GET changed the query, client or timeout")
			}
		}
		for _, request := range []*addressbook.V5ClusteringRequest{nil, {}} {
			service, body, calls := clusteringFixture(baseURL, http.MethodPost, nil, `{}`, 200, `{"clusters":[]}`)
			if result, err := service.GetClustersByFilter(request); err != nil || result == nil || result.Clusters == nil || *calls != 1 || !body.closed {
				t.Fatalf("empty POST = (%v, %v)", result, err)
			}
		}
	}
}

func TestV5AddressBookClustersFilter(t *testing.T) {
	precision := 12
	filter := json.RawMessage(`{"query":"Depot","selected_areas":[{"type":"circle","value":{"center":{"lat":40.1234567890123456789,"lng":0},"distance":100}}],"bounding_box":{"top":0,"left":-74.1234567890123456789,"bottom":-1,"right":0},"center":{"lat":0,"lng":-74.1234567890123456789},"distance":0,"display":"unrouted","assigned_member_id":9007199254740993,"is_assigned":false}`)
	request := &addressbook.V5ClusteringRequest{Clustering: &addressbook.V5ClusteringOptions{Precision: &precision}, Filter: filter}
	before := append([]byte(nil), filter...)
	want := `{"clustering":{"precision":12},"filter":` + string(filter) + `}`
	service, body, calls := clusteringFixture("https://example.invalid/modules", http.MethodPost, nil, want, 200, `{"clusters":[],"total":0}`)
	client := service.Client.Client
	if result, err := service.GetClustersByFilter(request); err != nil || result == nil || *calls != 1 || !body.closed {
		t.Fatalf("filtered clusters = (%v, %v)", result, err)
	}
	if string(filter) != string(before) || string(request.Filter) != string(before) || request.Clustering.Precision != &precision || precision != 12 ||
		service.Client.Client != client || client.Timeout != 3*time.Second {
		t.Fatal("POST changed filter bytes, options or configured client")
	}
	service, _, _ = clusteringFixture("https://example.invalid/modules", http.MethodPost, nil, `{"clustering":{},"filter":{}}`, 200, `{}`)
	if result, err := service.GetClustersByFilter(&addressbook.V5ClusteringRequest{Clustering: &addressbook.V5ClusteringOptions{}, Filter: json.RawMessage(`{}`)}); err != nil || result == nil {
		t.Fatalf("omitted precision = (%v, %v)", result, err)
	}
}

func TestV5AddressBookClustersResponse(t *testing.T) {
	response := `{"clusters":[{"geohash":"flat","lat":0,"lng":-74.1234567890123456789,"bbox":[[0,-74.1234567890123456789],[1,2]],"address_count":0},{"cluster":{"geohash":"nested","lat":40.1234567890123456789,"lng":0,"bbox":[[3,4],[5,6]]},"address_count":9007199254740993},{"geohash":"flat","bbox":[],"cluster":null,"address_count":null}],"total":9007199254740995}`
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		service, body, calls := clusteringFixture("https://example.invalid/modules", method, nil, `{}`, 200, response)
		var result *addressbook.V5ClusteringResult
		var err error
		if method == http.MethodGet {
			result, err = service.GetClusters(nil)
		} else {
			result, err = service.GetClustersByFilter(nil)
		}
		if err != nil || result == nil || len(result.Clusters) != 3 || result.Total == nil || result.Total.String() != "9007199254740995" || *calls != 1 || !body.closed {
			t.Fatalf("cluster response = (%v, %v)", result, err)
		}
		flat, nested, last := result.Clusters[0], result.Clusters[1], result.Clusters[2]
		if flat.Geohash != "flat" || flat.Latitude == nil || flat.Latitude.String() != "0" || flat.Longitude == nil || flat.Longitude.String() != "-74.1234567890123456789" ||
			len(flat.BoundingBox) != 2 || len(flat.BoundingBox[0]) != 2 || flat.BoundingBox[0][1].String() != "-74.1234567890123456789" || flat.BoundingBox[1][0].String() != "1" ||
			flat.AddressCount == nil || flat.AddressCount.String() != "0" || flat.Cluster != nil {
			t.Fatal("flat geometry, bounds order or explicit zero changed")
		}
		if nested.Geohash != "" || nested.Latitude != nil || nested.Longitude != nil || nested.BoundingBox != nil || nested.Cluster == nil ||
			nested.Cluster.Geohash != "nested" || nested.Cluster.Latitude == nil || nested.Cluster.Latitude.String() != "40.1234567890123456789" ||
			nested.Cluster.Longitude == nil || nested.Cluster.Longitude.String() != "0" || len(nested.Cluster.BoundingBox) != 2 || nested.Cluster.BoundingBox[1][1].String() != "6" ||
			nested.AddressCount == nil || nested.AddressCount.String() != "9007199254740993" {
			t.Fatal("nested geometry was flattened or lost precision")
		}
		if last.Geohash != "flat" || last.BoundingBox == nil || len(last.BoundingBox) != 0 || last.Latitude != nil || last.Longitude != nil || last.Cluster != nil || last.AddressCount != nil {
			t.Fatal("duplicate order or empty/null geometry changed")
		}
	}
	for _, tc := range []struct {
		response string
		nilRows  bool
	}{
		{`{}`, true},
		{`{"clusters":null,"total":null}`, true},
		{`{"clusters":[]}`, false},
	} {
		service, _, _ := clusteringFixture("https://example.invalid/modules", http.MethodGet, nil, "", 200, tc.response)
		result, err := service.GetClusters(nil)
		if err != nil || result == nil || len(result.Clusters) != 0 || (result.Clusters == nil) != tc.nilRows || result.Total != nil {
			t.Fatalf("empty cluster response = (%v, %v)", result, err)
		}
	}
}

func TestV5AddressBookClustersErrors(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		call := func(service *addressbook.V5Service) (*addressbook.V5ClusteringResult, error) {
			if method == http.MethodGet {
				return service.GetClusters(nil)
			}
			return service.GetClustersByFilter(nil)
		}
		for _, status := range []int{201, 202, 204, 404, 406, 500} {
			response := `{"errors":["synthetic rejection"]}`
			service, body, calls := clusteringFixture("https://example.invalid/modules", method, nil, `{}`, status, response)
			result, err := call(service)
			var httpError *addressbook.HTTPError
			if result != nil || !errors.As(err, &httpError) || !errors.Is(err, route4me.InvalidStatusCode) || httpError.StatusCode != status ||
				string(httpError.Body) != response || *calls != 1 || !body.closed || strings.Contains(err.Error(), "synthetic rejection") {
				t.Fatalf("HTTP failure = (%v, %v)", result, err)
			}
		}
		for _, response := range []string{"", "{", `{} {}`, `null`, `[]`, `17`, `{"clusters":{}}`, `{"clusters":[17]}`, `{"clusters":[{"lat":"bad"}]}`, `{"clusters":[{"bbox":[1,2]}]}`, `{"clusters":[{"cluster":{"lng":{}}}]}`, `{"total":{}}`} {
			service, body, _ := clusteringFixture("https://example.invalid/modules", method, nil, `{}`, 200, response)
			if result, err := call(service); result != nil || err == nil || !body.closed {
				t.Fatalf("invalid response = (%v, %v)", result, err)
			}
		}
		for _, status := range []int{200, 406} {
			service, body, _ := clusteringFixture("https://example.invalid/modules", method, nil, `{}`, status, "")
			body.Reader = io.MultiReader(strings.NewReader(`{"clusters":[]}`), v5DeletionBrokenBody{})
			if result, err := call(service); result != nil || !errors.Is(err, io.ErrUnexpectedEOF) || !body.closed {
				t.Fatalf("read failure = (%v, %v)", result, err)
			}
		}
		service, _, _ := clusteringFixture("https://example.invalid/modules", method, nil, `{}`, 200, `{}`)
		failure := errors.New("synthetic cluster transport failure")
		service.Client.Client.Transport = v5DeletionTransport(func(*http.Request) (*http.Response, error) { return nil, failure })
		if result, err := call(service); result != nil || !errors.Is(err, failure) {
			t.Fatalf("transport failure = (%v, %v)", result, err)
		}
	}
	service := addressbook.NewV5Service("example-key")
	calls := 0
	service.Client.Client.Transport = v5DeletionTransport(func(*http.Request) (*http.Response, error) { calls++; return nil, errors.New("unexpected request") })
	if result, err := service.GetClustersByFilter(&addressbook.V5ClusteringRequest{Filter: json.RawMessage(`{`)}); result != nil || err == nil || calls != 0 {
		t.Fatalf("invalid filter = (%v, %v), calls=%d", result, err, calls)
	}
}

func ExampleV5Service_GetClusters() {
	// The transport supplies synthetic data; a normal application initializes
	// addressbook.NewV5Service with its API key to use the published host.
	display, query := "routed", "Depot"
	service, _, _ := clusteringFixture("https://example.invalid/modules", http.MethodGet,
		url.Values{"display": {"routed"}, "query": {"Depot"}}, "", 200,
		`{"clusters":[{"geohash":"synthetic-a","lat":40,"lng":-74,"bbox":[[39,-75],[41,-73]],"address_count":3}],"total":3}`)
	result, err := service.GetClusters(&addressbook.V5ClusteringQuery{Display: &display, Query: &query})
	if err != nil {
		fmt.Println("Cluster lookup failed:", err)
		return
	}
	for _, cluster := range result.Clusters {
		fmt.Println(cluster.Geohash, cluster.AddressCount.String())
	}
	// Output: synthetic-a 3
}

func ExampleV5Service_GetClustersByFilter() {
	precision := 7
	service, _, _ := clusteringFixture("https://example.invalid/modules", http.MethodPost, nil,
		`{"clustering":{"precision":7},"filter":{"display":"unrouted","is_assigned":false}}`, 200,
		`{"clusters":[{"cluster":{"geohash":"synthetic-b","lat":40,"lng":-74,"bbox":[[39,-75],[41,-73]]},"address_count":2}],"total":2}`)
	result, err := service.GetClustersByFilter(&addressbook.V5ClusteringRequest{
		Clustering: &addressbook.V5ClusteringOptions{Precision: &precision},
		Filter:     json.RawMessage(`{"display":"unrouted","is_assigned":false}`),
	})
	if err != nil {
		fmt.Println("Cluster lookup failed:", err)
		return
	}
	for _, cluster := range result.Clusters {
		if cluster.Cluster != nil {
			fmt.Println(cluster.Cluster.Geohash, cluster.AddressCount.String())
		}
	}
	// Output: synthetic-b 2
}
