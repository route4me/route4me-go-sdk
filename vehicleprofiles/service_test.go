package vehicleprofiles

import (
	"encoding/json"
	"errors"
	"io"
	"io/ioutil"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

type profileTransport func(*http.Request) (*http.Response, error)

func (transport profileTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

func profileResponse(body string, status int) *http.Response {
	return &http.Response{StatusCode: status, Body: ioutil.NopCloser(strings.NewReader(body))}
}

func offlineService(transport profileTransport) *Service {
	service := NewServiceWithOptions("example-key", time.Second, "https://example.invalid")
	service.Client.Client.Transport = transport
	return service
}

func TestProfileServiceOptions(t *testing.T) {
	service := NewService("example-key")
	if service.Client.BaseURL != BaseURL || service.Client.APIKey != "example-key" ||
		service.Client.Client.Timeout != route4me.DefaultTimeout {
		t.Fatal("default service options were not preserved")
	}
}

func TestProfileOperations(t *testing.T) {
	name, zero, disabled := "Delivery van", 0.0, false
	profile := &Profile{Name: &name, Height: &zero, IsDefault: &disabled}
	for _, tc := range []struct {
		name, method, path, body, response string
		call                               func(*Service) (*Profile, error)
	}{
		{"get", http.MethodGet, endpoint + "/17", "", `{"vehicle_profile_id":17}`, func(s *Service) (*Profile, error) { return s.Get(17) }},
		{"create", http.MethodPost, endpoint, `{"name":"Delivery van","height":0,"is_default":false}`, `{"vehicle_profile_id":"17"}`, func(s *Service) (*Profile, error) { return s.Create(profile) }},
		{"update", http.MethodPatch, endpoint + "/17", `{"name":"Delivery van","height":0,"is_default":false}`, `{"vehicle_profile_id":17}`, func(s *Service) (*Profile, error) { return s.Update(17, profile) }},
		{"delete", http.MethodDelete, endpoint + "/17", `{}`, `{"vehicle_profile_id":17}`, func(s *Service) (*Profile, error) { return s.Delete(17) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			service := offlineService(func(request *http.Request) (*http.Response, error) {
				calls++
				if request.Method != tc.method || request.URL.Path != tc.path || request.URL.Host != "example.invalid" {
					t.Errorf("unexpected request %s %s", request.Method, request.URL)
				}
				wantQuery := url.Values{"api_key": {"example-key"}, "format": {"json"}}
				if !reflect.DeepEqual(request.URL.Query(), wantQuery) {
					t.Errorf("unexpected query %v", request.URL.Query())
				}
				if tc.body == "" {
					if request.Body != nil && request.Body != http.NoBody {
						t.Error("GET unexpectedly has a body")
					}
				} else {
					var got, want map[string]interface{}
					if err := json.NewDecoder(request.Body).Decode(&got); err != nil {
						t.Fatal(err)
					}
					if err := json.Unmarshal([]byte(tc.body), &want); err != nil {
						t.Fatal(err)
					}
					if !reflect.DeepEqual(got, want) || request.Header.Get("Content-Type") != "application/json" {
						t.Errorf("body = %v, want %v", got, want)
					}
				}
				return profileResponse(tc.response, http.StatusOK), nil
			})
			got, err := tc.call(service)
			if err != nil || got == nil || got.ID != "17" || calls != 1 {
				t.Fatalf("operation returned %v, %v after %d calls", got, err, calls)
			}
		})
	}
}

func TestProfileListForms(t *testing.T) {
	disabled, page, perPage := false, uint(2), uint(3)
	query := &Query{WithPagination: &disabled, Page: &page, PerPage: &perPage}
	for _, body := range []string{
		`[{"vehicle_profile_id":17}]`,
		`{"data":[{"vehicle_profile_id":"17"}],"current_page":2,"per_page":3,"total":4}`,
		`{"results":[{"vehicle_profile_id":17}]}`,
	} {
		service := offlineService(func(request *http.Request) (*http.Response, error) {
			want := url.Values{"api_key": {"example-key"}, "format": {"json"}, "with_pagination": {"0"}, "page": {"2"}, "per_page": {"3"}}
			if request.Method != http.MethodGet || request.URL.Path != endpoint || !reflect.DeepEqual(request.URL.Query(), want) {
				t.Errorf("unexpected list request %s %s", request.Method, request.URL)
			}
			return profileResponse(body, http.StatusOK), nil
		})
		got, err := service.List(query)
		if err != nil || got == nil || len(got.Data) != 1 || got.Data[0].ID != "17" {
			t.Fatalf("List returned %v, %v", got, err)
		}
		if strings.Contains(body, "current_page") && (got.CurrentPage != 2 || got.PerPage != 3 || got.Total != 4) {
			t.Fatalf("pagination metadata was lost: %+v", got)
		}
	}
	service := offlineService(func(request *http.Request) (*http.Response, error) {
		if len(request.URL.Query()) != 2 {
			t.Errorf("nil query added filters: %v", request.URL.Query())
		}
		return profileResponse(`[]`, http.StatusOK), nil
	})
	if got, err := service.List(nil); err != nil || got == nil || len(got.Data) != 0 {
		t.Fatalf("unfiltered empty list returned %v, %v", got, err)
	}
}

type brokenProfileBody struct{}

func (brokenProfileBody) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }
func (brokenProfileBody) Close() error             { return nil }

func TestProfileFailures(t *testing.T) {
	for _, status := range []int{http.StatusCreated, http.StatusNoContent, http.StatusNotAcceptable} {
		service := offlineService(func(*http.Request) (*http.Response, error) {
			return profileResponse("raw response", status), nil
		})
		_, err := service.Get(17)
		var responseError *HTTPError
		if !errors.As(err, &responseError) || responseError.StatusCode != status ||
			string(responseError.Body) != "raw response" || !errors.Is(err, route4me.InvalidStatusCode) {
			t.Fatalf("status %d returned unexpected error: %v", status, err)
		}
	}
	for _, status := range []int{http.StatusOK, http.StatusBadGateway} {
		service := offlineService(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: status, Body: brokenProfileBody{}}, nil
		})
		if _, err := service.Get(17); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("body-read failure was lost for status %d: %v", status, err)
		}
	}
	transportError := errors.New("offline transport failure")
	service := offlineService(func(*http.Request) (*http.Response, error) { return nil, transportError })
	if _, err := service.Get(17); !errors.Is(err, transportError) {
		t.Fatalf("transport error was lost: %v", err)
	}
	for _, body := range []string{"", "not json", "{}", "null"} {
		service := offlineService(func(*http.Request) (*http.Response, error) { return profileResponse(body, http.StatusOK), nil })
		if _, err := service.List(nil); err == nil {
			t.Errorf("invalid list body %q succeeded", body)
		}
	}
}

func TestProfileInputValidation(t *testing.T) {
	service := offlineService(func(*http.Request) (*http.Response, error) {
		t.Fatal("invalid input sent a request")
		return nil, nil
	})
	for _, id := range []int64{0, -1} {
		if _, err := service.Get(id); err == nil {
			t.Error("Get accepted an invalid ID")
		}
		if _, err := service.Update(id, &Profile{}); err == nil {
			t.Error("Update accepted an invalid ID")
		}
		if _, err := service.Delete(id); err == nil {
			t.Error("Delete accepted an invalid ID")
		}
	}
	if _, err := service.Create(nil); err == nil {
		t.Error("Create accepted nil")
	}
	if _, err := service.Update(17, nil); err == nil {
		t.Error("Update accepted nil")
	}
}
