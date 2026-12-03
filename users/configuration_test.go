package users_test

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

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/users"
)

// configurationService uses only synthetic preferences and an in-memory
// transport. No configuration is read from or written to a real account.
func configurationService(method string, query url.Values, body map[string]string, status int, response string) *users.Service {
	query.Set("api_key", "example-key")
	query.Set("format", "json")
	client := route4me.NewClientWithOptions("example-key", route4me.DefaultTimeout, "https://example.invalid")
	client.Client.Transport = userReadTransport(func(request *http.Request) (*http.Response, error) {
		if request.Method != method || request.URL.Scheme != "https" || request.URL.Host != "example.invalid" || request.URL.Path != "/api.v4/configuration-settings.php" {
			return nil, errors.New("unexpected configuration endpoint or method")
		}
		if !reflect.DeepEqual(request.URL.Query(), query) {
			return nil, errors.New("unexpected configuration query")
		}
		var data []byte
		if request.Body != nil {
			var err error
			data, err = io.ReadAll(request.Body)
			if err != nil {
				return nil, err
			}
		}
		if body == nil {
			if len(data) != 0 || request.Header.Get("Content-Type") != "" {
				return nil, errors.New("unexpected configuration GET body or content type")
			}
		} else {
			if request.Header.Get("Content-Type") != "application/json" {
				return nil, errors.New("expected configuration JSON content type")
			}
			var got map[string]string
			if err := json.Unmarshal(data, &got); err != nil {
				return nil, err
			}
			if !reflect.DeepEqual(got, body) {
				return nil, errors.New("unexpected configuration JSON fields")
			}
		}
		return &http.Response{
			StatusCode: status,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(response)),
		}, nil
	})
	return &users.Service{Client: client}
}

func ExampleService_AddConfigEntry() {
	// Create a preference through the v4 configuration endpoint. This fixture
	// also represents the POST operation called modify_config in the C/C++ SDKs.
	service := configurationService(http.MethodPost, url.Values{},
		map[string]string{"config_key": "example_display_units", "config_value": "metric"},
		http.StatusOK, `{"result":"OK","affected":1}`)
	created, err := service.AddConfigEntry("example_display_units", "metric")
	if err != nil {
		fmt.Println(err)
		return
	}
	if !created {
		fmt.Println("preference was not created")
		return
	}
	// The returned bool reflects the result field, not the affected count.
	fmt.Println("preference created:", created)
	// Output: preference created: true
}

func ExampleService_GetConfigEntry() {
	// Retrieve one preference by its key.
	service := configurationService(http.MethodGet, url.Values{"config_key": {"example_display_units"}}, nil,
		http.StatusOK, `{"result":"OK","data":[{"member_id":42,"config_key":"example_display_units","config_value":"metric"}]}`)
	value, err := service.GetConfigEntry("example_display_units")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("display units:", value)
	// Output: display units: metric
}

func ExampleService_UpdateConfigEntry() {
	// Replace an existing preference value using PUT.
	service := configurationService(http.MethodPut, url.Values{},
		map[string]string{"config_key": "example_display_units", "config_value": "imperial"},
		http.StatusOK, `{"result":"OK","affected":1}`)
	updated, err := service.UpdateConfigEntry("example_display_units", "imperial")
	if err != nil {
		fmt.Println(err)
		return
	}
	if !updated {
		fmt.Println("preference was not updated")
		return
	}
	fmt.Println("preference updated:", updated)
	// Output: preference updated: true
}

func ExampleService_DeleteConfigEntry() {
	// Delete one preference using a JSON body containing only config_key.
	service := configurationService(http.MethodDelete, url.Values{},
		map[string]string{"config_key": "example_display_units"},
		http.StatusOK, `{"result":"OK","affected":1}`)
	deleted, err := service.DeleteConfigEntry("example_display_units")
	if err != nil {
		fmt.Println(err)
		return
	}
	if !deleted {
		fmt.Println("preference was not deleted")
		return
	}
	fmt.Println("preference deleted:", deleted)
	// Output: preference deleted: true
}

func ExampleService_GetConfigValues() {
	// Omitting config_key lists all member preferences. The fixture contains
	// only benign example values; do not log real account configuration.
	service := configurationService(http.MethodGet, url.Values{}, nil,
		http.StatusOK, `{"result":"OK","data":[{"member_id":42,"config_key":"example_display_units","config_value":"metric"},{"member_id":42,"config_key":"example_map_style","config_value":"light"}]}`)
	entries, err := service.GetConfigValues()
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, entry := range entries {
		fmt.Printf("%s: %s\n", entry.Key, entry.Value)
	}
	// Output:
	// example_display_units: metric
	// example_map_style: light
}

func TestConfigurationReadResponses(t *testing.T) {
	key := "example label +/?&="
	service := configurationService(http.MethodGet, url.Values{"config_key": {key}}, nil,
		http.StatusOK, `{"result":"OK","data":[{"member_id":42,"config_key":"example label +/?&=","config_value":""}]}`)
	value, err := service.GetConfigEntry(key)
	if err != nil || value != "" {
		t.Fatalf("empty stored value = %q, %v; want empty value without error", value, err)
	}
	for _, body := range []string{
		`{"result":"OK","data":[]}`,
		`{"result":"OK","data":null}`,
		`{"result":"OK"}`,
		`{"result":"OK","data":[{"config_value":"metric"},{"config_value":"imperial"}]}`,
	} {
		service = configurationService(http.MethodGet, url.Values{"config_key": {key}}, nil, http.StatusOK, body)
		value, err = service.GetConfigEntry(key)
		if err == nil || value != "" {
			t.Errorf("expected an error when a single key has no unique entry, got %q, %v", value, err)
		}
	}
	service = configurationService(http.MethodGet, url.Values{}, nil, http.StatusOK, `{"result":"OK","data":[]}`)
	entries, err := service.GetConfigValues()
	if err != nil || len(entries) != 0 {
		t.Fatalf("empty list = %v, %v", entries, err)
	}
	service = configurationService(http.MethodGet, url.Values{}, nil, http.StatusOK,
		`{"result":"OK","data":[{"member_id":42,"config_key":"example_display_units","config_value":"metric"}]}`)
	entries, err = service.GetConfigValues()
	want := []users.KeyValue{{MemberID: 42, Key: "example_display_units", Value: "metric"}}
	if err != nil || !reflect.DeepEqual(entries, want) {
		t.Fatalf("list = %v, %v; want %v", entries, err, want)
	}
}

func TestConfigurationWriteResults(t *testing.T) {
	key, value := "example label +/?&=", "light & readable"
	operations := []struct {
		method string
		call   func(*users.Service) (bool, error)
	}{
		{http.MethodPost, func(service *users.Service) (bool, error) { return service.AddConfigEntry(key, value) }},
		{http.MethodPut, func(service *users.Service) (bool, error) { return service.UpdateConfigEntry(key, value) }},
		{http.MethodDelete, func(service *users.Service) (bool, error) { return service.DeleteConfigEntry(key) }},
	}
	for _, operation := range operations {
		for _, result := range []string{"OK", "ERROR"} {
			t.Run(operation.method+"/"+result, func(t *testing.T) {
				body := map[string]string{"config_key": key}
				if operation.method != http.MethodDelete {
					body["config_value"] = value
				}
				service := configurationService(operation.method, url.Values{}, body, http.StatusOK,
					fmt.Sprintf(`{"result":%q,"affected":0}`, result))
				ok, err := operation.call(service)
				if err != nil || ok != (result == "OK") {
					t.Fatalf("write result = %v, %v for %q", ok, err, result)
				}
			})
		}
	}
}

func TestConfigurationErrors(t *testing.T) {
	operations := []struct {
		name string
		call func(*users.Service) error
	}{
		{"Add", func(service *users.Service) error {
			_, err := service.AddConfigEntry("example_theme", "light")
			return err
		}},
		{"Update", func(service *users.Service) error {
			_, err := service.UpdateConfigEntry("example_theme", "dark")
			return err
		}},
		{"Delete", func(service *users.Service) error { _, err := service.DeleteConfigEntry("example_theme"); return err }},
		{"Get", func(service *users.Service) error { _, err := service.GetConfigEntry("example_theme"); return err }},
		{"List", func(service *users.Service) error { _, err := service.GetConfigValues(); return err }},
	}
	transportError := errors.New("synthetic transport failure")
	cases := []struct {
		name   string
		status int
		body   string
		err    error
	}{
		{name: "transport", err: transportError},
		{name: "API", status: http.StatusBadRequest, body: `{"errors":["synthetic configuration error"]}`},
		{name: "HTTP", status: http.StatusBadGateway, body: "unavailable"},
		{name: "malformed JSON", status: http.StatusOK, body: "{"},
		{name: "wrong envelope", status: http.StatusOK, body: "[]"},
	}
	for _, operation := range operations {
		for _, test := range cases {
			t.Run(operation.name+"/"+test.name, func(t *testing.T) {
				client := route4me.NewClientWithOptions("example-key", route4me.DefaultTimeout, "https://example.invalid")
				client.Client.Transport = userReadTransport(func(*http.Request) (*http.Response, error) {
					if test.err != nil {
						return nil, test.err
					}
					return &http.Response{StatusCode: test.status, Body: io.NopCloser(strings.NewReader(test.body)), Header: make(http.Header)}, nil
				})
				err := operation.call(&users.Service{Client: client})
				if err == nil {
					t.Fatal("expected error")
				}
				if test.err != nil && !errors.Is(err, test.err) {
					t.Errorf("transport error = %v, want %v", err, test.err)
				}
				if test.name == "API" && err.Error() != "synthetic configuration error" {
					t.Errorf("API error = %v", err)
				}
				if test.name == "HTTP" && err != route4me.InvalidStatusCode {
					t.Errorf("HTTP error = %v, want InvalidStatusCode", err)
				}
			})
		}
	}
}
