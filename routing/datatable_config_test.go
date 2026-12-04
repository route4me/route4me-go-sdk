package routing_test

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
	"github.com/route4me/route4me-go-sdk/routing"
)

var dataTableReads = []struct {
	name, path string
	get        func(*routing.V5Service) (*routing.DataTableConfig, error)
}{
	{"standard", "/api/v5.0/routes/datatable/config", (*routing.V5Service).GetDataTableConfig},
	{"fallback", "/api/v5.0/routes/fallback/datatable/config", (*routing.V5Service).GetDataTableFallbackConfig},
}

// This fixture accepts one exact synthetic request and never uses the network.
func dataTableFixture(baseURL, path string, status int, response string) (*routing.V5Service, *int, *routeStatusBody) {
	const apiKey = "synthetic +&? key"
	var service *routing.V5Service
	if baseURL == "" {
		service = routing.NewV5Service(apiKey)
		baseURL = "https://wh.route4me.com/modules"
	} else {
		service = routing.NewV5ServiceWithOptions(apiKey, 7*time.Second, baseURL)
	}
	expected, err := url.Parse(baseURL)
	if err != nil {
		panic(err)
	}
	calls := 0
	body := &routeStatusBody{Reader: strings.NewReader(response)}
	service.Client.Client.Transport = calendarTransport(func(request *http.Request) (*http.Response, error) {
		calls++
		if calls != 1 || request.Method != http.MethodGet || request.URL.Scheme != expected.Scheme ||
			request.URL.Host != expected.Host || request.URL.EscapedPath() != expected.EscapedPath()+path ||
			!reflect.DeepEqual(request.URL.Query(), url.Values{"api_key": {apiKey}, "format": {"json"}}) ||
			request.ContentLength != 0 || request.Header.Get("Content-Type") != "" {
			return nil, errors.New("unexpected datatable request")
		}
		if request.Body != nil {
			defer request.Body.Close()
			sent, err := io.ReadAll(request.Body)
			if err != nil || len(sent) != 0 {
				return nil, errors.New("unexpected datatable request body")
			}
		}
		return &http.Response{StatusCode: status, Body: body}, nil
	})
	return service, &calls, body
}

func TestRouteDataTableConfigRequests(t *testing.T) {
	for _, operation := range dataTableReads {
		for _, baseURL := range []string{"", "https://example.invalid/custom/modules"} {
			t.Run(operation.name+baseURL, func(t *testing.T) {
				service, calls, body := dataTableFixture(baseURL, operation.path, 200, `{}`)
				client := service.Client.Client
				transport := client.Transport
				result, err := operation.get(service)
				if err != nil || result == nil || result.APICapabilities != nil || result.APIPreferences != nil || string(result.Raw) != `{}` || *calls != 1 || !body.closed {
					t.Fatalf("configuration request failed: %v", err)
				}
				wantTimeout := 7 * time.Second
				if baseURL == "" {
					wantTimeout = route4me.DefaultTimeout
				}
				if service.Client.Client != client || reflect.ValueOf(client.Transport).Pointer() != reflect.ValueOf(transport).Pointer() || client.Timeout != wantTimeout {
					t.Fatal("configured client, transport or timeout changed")
				}
			})
		}
	}
}

func TestRouteDataTableConfigResponse(t *testing.T) {
	const response = `{"api_capabilities":{"sortable_fields":["route_name","future_field","route_name"],"sortable_fields_combinations":[["route_name","created"],[],null,["created","route_name"]],"multi_sorting_enabled":false,"filterable_fields":[],"search":true,"future_limit":9007199254740993},"api_preferences":{"force_server_side_search":false,"partial_load":true,"simple_pagination":null,"future":{"threshold":0.1234567890123456789}},"future_setting":{"enabled":false}}`
	for _, operation := range dataTableReads {
		t.Run(operation.name, func(t *testing.T) {
			service, _, body := dataTableFixture("https://example.invalid", operation.path, 200, response)
			result, err := operation.get(service)
			if err != nil || result == nil || result.APICapabilities == nil || result.APIPreferences == nil || !body.closed {
				t.Fatalf("configuration decoding failed: %v", err)
			}
			capabilities, preferences := result.APICapabilities, result.APIPreferences
			if !reflect.DeepEqual(capabilities.SortableFields, []string{"route_name", "future_field", "route_name"}) ||
				!reflect.DeepEqual(capabilities.SortableFieldsCombinations, [][]string{{"route_name", "created"}, {}, nil, {"created", "route_name"}}) ||
				capabilities.FilterableFields == nil || len(capabilities.FilterableFields) != 0 ||
				capabilities.MultiSortingEnabled == nil || *capabilities.MultiSortingEnabled || capabilities.Search == nil || !*capabilities.Search ||
				preferences.ForceServerSideSearch == nil || *preferences.ForceServerSideSearch || preferences.PartialLoad == nil || !*preferences.PartialLoad || preferences.SimplePagination != nil {
				t.Fatal("field order, combinations, explicit flags or nullable values changed")
			}
			if string(result.Raw) != response {
				t.Fatal("complete response or unknown values were not retained exactly")
			}
			for _, empty := range []string{`{"api_capabilities":null,"api_preferences":null}`, `{"api_capabilities":{},"api_preferences":{}}`, `{"api_capabilities":{"sortable_fields":null,"sortable_fields_combinations":[],"filterable_fields":null,"search":null},"api_preferences":{"simple_pagination":false}}`} {
				service, _, _ = dataTableFixture("https://example.invalid", operation.path, 200, empty)
				result, err = operation.get(service)
				if err != nil || result == nil || string(result.Raw) != empty {
					t.Fatalf("optional configuration values failed: %v", err)
				}
				if result.APICapabilities != nil && (result.APICapabilities.SortableFields != nil || result.APICapabilities.FilterableFields != nil || result.APICapabilities.Search != nil) {
					t.Fatal("missing or null fields changed")
				}
				if result.APIPreferences != nil && result.APIPreferences.SimplePagination != nil && *result.APIPreferences.SimplePagination {
					t.Fatal("explicit false changed")
				}
			}
		})
	}
}

type dataTableReadError struct{}

func (dataTableReadError) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestRouteDataTableConfigErrors(t *testing.T) {
	for _, operation := range dataTableReads {
		for _, tc := range []struct {
			name, response string
			status         int
			readError      bool
		}{
			{"null", `null`, 200, false},
			{"array", `[]`, 200, false},
			{"syntax", `{`, 200, false},
			{"trailing", `{} {}`, 200, false},
			{"wrong bool", `{"api_preferences":{"partial_load":"false"}}`, 200, false},
			{"partial", `{"api_capabilities":{"sortable_fields":["valid",1]}}`, 200, false},
			{"created", `{}`, 201, false},
			{"no content", ``, 204, false},
			{"HTTP", `unavailable`, 503, false},
			{"API errors", `{"errors":["synthetic error"]}`, 400, false},
			{"read", `{}`, 200, true},
		} {
			t.Run(operation.name+"/"+tc.name, func(t *testing.T) {
				service, calls, body := dataTableFixture("https://example.invalid", operation.path, tc.status, tc.response)
				if tc.readError {
					body.Reader = io.MultiReader(body.Reader, dataTableReadError{})
				}
				result, err := operation.get(service)
				if err == nil || result != nil || *calls != 1 || !body.closed {
					t.Fatal("expected one failed request with no partial result")
				}
				switch {
				case tc.readError:
					if !errors.Is(err, io.ErrUnexpectedEOF) {
						t.Fatal("body read error lost")
					}
				case tc.name == "API errors":
					if err.Error() != "synthetic error" {
						t.Fatal("shared client API error behavior changed")
					}
				case tc.status != http.StatusOK:
					if !errors.Is(err, route4me.InvalidStatusCode) {
						t.Fatal("shared client HTTP error behavior changed")
					}
				case tc.name == "syntax" || tc.name == "trailing":
					var syntaxError *json.SyntaxError
					if !errors.As(err, &syntaxError) {
						t.Fatal("JSON error lost")
					}
				}
			})
		}
		service, _, _ := dataTableFixture("https://example.invalid", operation.path, 200, `{}`)
		failure := errors.New("synthetic transport failure")
		calls := 0
		service.Client.Client.Transport = calendarTransport(func(*http.Request) (*http.Response, error) {
			calls++
			return nil, failure
		})
		if result, err := operation.get(service); result != nil || !errors.Is(err, failure) || calls != 1 {
			t.Fatal("transport error or request count changed")
		}
	}
}

func ExampleV5Service_GetDataTableConfig() {
	// The synthetic transport is installed before any request. For a configured
	// account, use NewV5Service with its API key and the published default host.
	service, _, _ := dataTableFixture("https://example.invalid", "/api/v5.0/routes/datatable/config", 200,
		`{"api_capabilities":{"sortable_fields":["route_name","created"],"search":true}}`)
	config, err := service.GetDataTableConfig()
	if err != nil {
		fmt.Println("Configuration failed:", err)
		return
	}
	fmt.Println(config.APICapabilities.SortableFields)
	fmt.Println(*config.APICapabilities.Search)
	// Output:
	// [route_name created]
	// true
}

func ExampleV5Service_GetDataTableFallbackConfig() {
	// Read the fallback configuration directly with a strict offline transport.
	service, _, _ := dataTableFixture("https://example.invalid", "/api/v5.0/routes/fallback/datatable/config", 200,
		`{"api_preferences":{"partial_load":true,"simple_pagination":false}}`)
	config, err := service.GetDataTableFallbackConfig()
	if err != nil {
		fmt.Println("Configuration failed:", err)
		return
	}
	fmt.Println(*config.APIPreferences.PartialLoad, *config.APIPreferences.SimplePagination)
	// Output: true false
}
