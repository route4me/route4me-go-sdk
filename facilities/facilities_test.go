package facilities

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

type facilityTransport func(*http.Request) (*http.Response, error)

func (f facilityTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type facilityBody struct {
	io.Reader
	closed bool
}

func (b *facilityBody) Close() error { b.closed = true; return nil }

type facilityReadError struct{ err error }

func (r facilityReadError) Read([]byte) (int, error) { return 0, r.err }

type facilityTimeout struct{}

func (facilityTimeout) Error() string { return "synthetic timeout" }
func (facilityTimeout) Timeout() bool { return true }

func facilityFixture(t *testing.T, method, path string, query url.Values, requestBody, responseBody string, status int) (*Service, *facilityBody) {
	t.Helper()
	s := NewServiceWithOptions("synthetic-key", 7*time.Second, "https://facilities.invalid/modules")
	body := &facilityBody{Reader: strings.NewReader(responseBody)}
	calls := 0
	s.Client.Client.Transport = facilityTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if calls != 1 {
			t.Fatal("unexpected additional request")
		}
		if r.Method != method || r.URL.Scheme != "https" || r.URL.Host != "facilities.invalid" || r.URL.EscapedPath() != "/modules"+path {
			t.Fatal("unexpected request method or location")
		}
		wantQuery := url.Values{"api_key": {"synthetic-key"}}
		for key, values := range query {
			wantQuery[key] = values
		}
		if !reflect.DeepEqual(r.URL.Query(), wantQuery) || r.Header.Get("Accept") != "application/json" || r.Header.Get("Authorization") != "" {
			t.Fatal("unexpected query or headers")
		}
		if requestBody == "" {
			if r.Body != nil || r.ContentLength != 0 || r.Header.Get("Content-Type") != "" {
				t.Fatal("unexpected request body")
			}
		} else {
			if r.Body == nil || r.Header.Get("Content-Type") != "application/json" {
				t.Fatal("missing JSON request body")
			}
			actual, err := io.ReadAll(r.Body)
			if err != nil {
				t.Fatal(err)
			}
			var got, want map[string]json.RawMessage
			if json.Unmarshal(actual, &got) != nil || json.Unmarshal([]byte(requestBody), &want) != nil || !reflect.DeepEqual(got, want) {
				t.Fatal("unexpected JSON fields or values")
			}
		}
		return &http.Response{StatusCode: status, Header: http.Header{"Location": {"https://redirect.invalid/"}}, Body: body, Request: r}, nil
	})
	t.Cleanup(func() {
		if calls != 1 || !body.closed {
			t.Fatalf("request count %d, body closed %t", calls, body.closed)
		}
	})
	return s, body
}

func TestFacilitiesRequests(t *testing.T) {
	t.Run("defaults", func(t *testing.T) {
		s := NewService("synthetic-key")
		if s.Client.BaseURL != BaseURL || s.Client.Client.Timeout != route4me.DefaultTimeout {
			t.Fatal("constructor defaults changed")
		}
		calls := 0
		s.Client.Client.Transport = facilityTransport(func(r *http.Request) (*http.Response, error) {
			calls++
			if calls != 1 || r.Method != http.MethodGet || r.URL.Scheme != "https" || r.URL.Host != "wh.route4me.com" || r.URL.Path != "/modules"+endpoint || r.Body != nil || r.URL.RawQuery != "api_key=synthetic-key" {
				t.Fatal("unexpected default request")
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"data":[]}`)), Header: http.Header{}, Request: r}, nil
		})
		page, err := s.List(nil)
		if err != nil || page == nil || page.Data == nil || calls != 1 {
			t.Fatal("default list failed")
		}
	})
	t.Run("filters", func(t *testing.T) {
		zero, page, kind := int64(0), int64(4), int64(9223372036854775807)
		search := "synthetic & + /"
		options := &ListOptions{Page: &page, PerPage: &zero, Status: &zero, FacilityTypeID: &kind, SearchQuery: &search}
		before := *options
		s, _ := facilityFixture(t, "GET", endpoint, url.Values{"page": {"4"}, "per_page": {"0"}, "status": {"0"}, "facility_type_id": {"9223372036854775807"}, "search_query": {search}}, "", `{"data":[]}`, 200)
		client := s.Client.Client
		redirects := 0
		client.CheckRedirect = func(*http.Request, []*http.Request) error { redirects++; return nil }
		if _, err := s.List(options); err != nil || !reflect.DeepEqual(before, *options) || s.Client.Client != client || client.Timeout != 7*time.Second {
			t.Fatal("filtered request or caller preservation failed")
		}
		if client.CheckRedirect(nil, nil) != nil || redirects != 1 {
			t.Fatal("caller redirect policy changed")
		}
	})
	t.Run("empty search", func(t *testing.T) {
		empty := ""
		s, _ := facilityFixture(t, "GET", endpoint, url.Values{"search_query": {""}}, "", `{}`, 200)
		if _, err := s.List(&ListOptions{SearchQuery: &empty}); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("get escaped ID", func(t *testing.T) {
		id := "synthetic/id ?#%"
		s, _ := facilityFixture(t, "GET", endpoint+"/"+url.PathEscape(id), nil, "", `{"facility_id":"synthetic"}`, 200)
		if got, err := s.Get(id); err != nil || got.ID != "synthetic" {
			t.Fatal("get failed")
		}
	})
	t.Run("get type", func(t *testing.T) {
		s, _ := facilityFixture(t, "GET", endpoint+"/types/9223372036854775807", nil, "", `{"facility_type_id":9223372036854775807}`, 200)
		if got, err := s.GetType(9223372036854775807); err != nil || got.ID.String() != "9223372036854775807" {
			t.Fatal("type get failed")
		}
	})
	t.Run("list types", func(t *testing.T) {
		s, _ := facilityFixture(t, "GET", endpoint+"/types", nil, "", `{"data":[{"facility_type_id":2},{"facility_type_id":1}]}`, 200)
		if got, err := s.ListTypes(); err != nil || len(got.Data) != 2 || got.Data[0].ID.String() != "2" {
			t.Fatal("type list order lost")
		}
	})
	t.Run("update explicit values", func(t *testing.T) {
		empty, zero, no := "", int64(0), false
		coordinate := json.Number("0")
		types := []TypeAssignment{{ID: 9223372036854775807, IsDefault: &no}}
		input := &UpdateRequest{Alias: &empty, Address: &empty, Coordinates: &Coordinates{Lat: &coordinate, Lng: &coordinate}, Types: &types, Status: &zero}
		s, _ := facilityFixture(t, "PUT", endpoint+"/synthetic%2Fid", nil, `{"facility_alias":"","address":"","coordinates":{"lat":0,"lng":0},"facility_types":[{"facility_type_id":9223372036854775807,"is_default":false}],"status":0}`, `{}`, 200)
		if _, err := s.Update("synthetic/id", input); err != nil || len(types) != 1 || types[0].ID != 9223372036854775807 || *input.Status != 0 {
			t.Fatal("explicit fields or input ownership failed")
		}
	})
	for _, tc := range []struct {
		name  string
		input *UpdateRequest
		body  string
	}{
		{"omitted", &UpdateRequest{}, `{}`},
		{"empty types", &UpdateRequest{Types: &[]TypeAssignment{}}, `{"facility_types":[]}`},
		{"null types", &UpdateRequest{Types: new([]TypeAssignment)}, `{"facility_types":null}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, _ := facilityFixture(t, "PUT", endpoint+"/synthetic", nil, tc.body, `{}`, 200)
			if _, err := s.Update("synthetic", tc.input); err != nil {
				t.Fatal(err)
			}
		})
	}
	t.Run("delete array", func(t *testing.T) {
		s, _ := facilityFixture(t, "DELETE", endpoint+"/synthetic%2Fid", nil, "", `[{"facility_id":"second"},{"facility_id":"first"}]`, 200)
		if got, err := s.Delete("synthetic/id"); err != nil || len(got) != 2 || got[0].ID != "second" {
			t.Fatal("delete array order lost")
		}
	})
}

func TestFacilitiesResponses(t *testing.T) {
	t.Run("precision and nulls", func(t *testing.T) {
		s, _ := facilityFixture(t, "GET", endpoint, nil, "", `{"data":[{"facility_id":"synthetic","root_member_id":184467440737095516160,"status":0,"created_at":9007199254740993,"updated_at":null,"facility_alias":"","address":null,"coordinates":{"lat":1.1234567890123456789,"lng":0},"facility_types":[{"facility_type_id":9007199254740993,"facility_type_alias":"synthetic","is_default":false}]}],"current_page":0,"per_page":0,"last_page":1,"total":184467440737095516160,"from":null,"to":0,"next_page_url":"https://never-follow.invalid/","prev_page_url":null}`, 200)
		got, err := s.List(nil)
		if err != nil || len(got.Data) != 1 {
			t.Fatal("list response failed")
		}
		f := got.Data[0]
		if f.RootMemberID.String() != "184467440737095516160" || f.CreatedAt.String() != "9007199254740993" || f.UpdatedAt != nil || f.Status.String() != "0" || f.Address != nil || f.Alias == nil || *f.Alias != "" || f.Coordinates.Lat.String() != "1.1234567890123456789" || f.Types[0].ID.String() != "9007199254740993" || *f.Types[0].IsDefault || got.Total.String() != "184467440737095516160" || got.From != nil || got.To.String() != "0" || got.PrevPageURL != nil {
			t.Fatal("response values lost precision or presence")
		}
	})
	for _, body := range []string{`[]`, `null`} {
		t.Run("delete "+body, func(t *testing.T) {
			s, _ := facilityFixture(t, "DELETE", endpoint+"/synthetic", nil, "", body, 200)
			got, err := s.Delete("synthetic")
			if err != nil || len(got) != 0 || (got == nil) != (body == `null`) {
				t.Fatal("empty deletion response rejected or changed")
			}
		})
	}
	for _, body := range []string{`{"data":[]}`, `{"data":null}`, `{}`} {
		t.Run("page "+body, func(t *testing.T) {
			s, _ := facilityFixture(t, "GET", endpoint, nil, "", body, 200)
			got, err := s.List(nil)
			if err != nil || (got.Data != nil) != (body == `{"data":[]}`) || got.Total != nil {
				t.Fatal("empty page distinction lost")
			}
		})
	}
}

func TestFacilitiesCreate(t *testing.T) {
	alias, address, enabled := "Depot", "", false
	lat, lng := json.Number("0"), json.Number("1.234567890123456789")
	types := []TypeAssignment{{ID: 9007199254740993, IsDefault: &enabled}}
	status := int64(0)
	const body = `{"facility_alias":"Depot","address":"","coordinates":{"lat":0,"lng":1.234567890123456789},"facility_types":[{"facility_type_id":9007199254740993,"is_default":false}],"status":0}`
	s, _ := facilityFixture(t, "POST", endpoint, nil, body, `{"facility_id":"f1","facility_alias":"Depot"}`, 201)
	input := &CreateRequest{Alias: &alias, Address: &address, Coordinates: &Coordinates{Lat: &lat, Lng: &lng}, Types: &types, Status: &status}
	result, err := s.Create(input)
	if err != nil || result == nil || result.ID != "f1" || result.Alias == nil || *result.Alias != alias {
		t.Fatal("created facility or request changed")
	}
	if result, err := s.Create(nil); err == nil || result != nil {
		t.Fatal("missing create request accepted")
	}
}

func facilityOperation(s *Service, name string) error {
	switch name {
	case "create":
		_, err := s.Create(&CreateRequest{})
		return err
	case "get":
		_, err := s.Get("synthetic")
		return err
	case "list":
		_, err := s.List(nil)
		return err
	case "type":
		_, err := s.GetType(1)
		return err
	case "types":
		_, err := s.ListTypes()
		return err
	case "update":
		_, err := s.Update("synthetic", &UpdateRequest{})
		return err
	default:
		_, err := s.Delete("synthetic")
		return err
	}
}

func TestFacilitiesStatusAndErrors(t *testing.T) {
	for _, operation := range []struct{ name, method, path, request, valid string }{
		{"create", "POST", endpoint, `{}`, `{}`},
		{"get", "GET", endpoint + "/synthetic", "", `{}`},
		{"list", "GET", endpoint, "", `{"data":[]}`},
		{"type", "GET", endpoint + "/types/1", "", `{}`},
		{"types", "GET", endpoint + "/types", "", `{"data":[]}`},
		{"update", "PUT", endpoint + "/synthetic", `{}`, `{}`},
		{"delete", "DELETE", endpoint + "/synthetic", "", `[]`},
	} {
		t.Run(operation.name, func(t *testing.T) {
			for _, status := range []int{200, 201, 299, 302, 400, 500} {
				t.Run(http.StatusText(status), func(t *testing.T) {
					s, _ := facilityFixture(t, operation.method, operation.path, nil, operation.request, operation.valid, status)
					err := facilityOperation(s, operation.name)
					if status < 300 {
						if err != nil {
							t.Fatal(err)
						}
					} else {
						var failure *HTTPError
						if !errors.As(err, &failure) || !errors.Is(err, route4me.InvalidStatusCode) || failure.StatusCode != status || string(failure.Body) != operation.valid || strings.Contains(err.Error(), operation.valid) {
							t.Fatal("HTTP failure metadata lost")
						}
					}
				})
			}
			for _, body := range []string{"", "{", "true", `"scalar"`, `{} trailing`, "\u00a0{}"} {
				t.Run("invalid "+body, func(t *testing.T) {
					s, _ := facilityFixture(t, operation.method, operation.path, nil, operation.request, body, 200)
					if facilityOperation(s, operation.name) == nil {
						t.Fatal("invalid success accepted")
					}
				})
			}
			t.Run("wrong shape", func(t *testing.T) {
				wrong := `[]`
				if operation.name == "delete" {
					wrong = `{}`
				}
				s, _ := facilityFixture(t, operation.method, operation.path, nil, operation.request, wrong, 200)
				if facilityOperation(s, operation.name) == nil {
					t.Fatal("wrong response shape accepted")
				}
			})
			t.Run("partial read precedes status", func(t *testing.T) {
				cause := errors.New("synthetic read failure")
				s, body := facilityFixture(t, operation.method, operation.path, nil, operation.request, "", 500)
				body.Reader = io.MultiReader(strings.NewReader(operation.valid), facilityReadError{cause})
				if err := facilityOperation(s, operation.name); !errors.Is(err, cause) || errors.Is(err, route4me.InvalidStatusCode) {
					t.Fatal("read error masked by status")
				}
			})
		})
	}
	t.Run("null object", func(t *testing.T) {
		s, _ := facilityFixture(t, "GET", endpoint+"/synthetic", nil, "", `null`, 200)
		if got, err := s.Get("synthetic"); got != nil || err == nil {
			t.Fatal("null resource accepted")
		}
	})
	t.Run("safe decoding error", func(t *testing.T) {
		s, _ := facilityFixture(t, "GET", endpoint+"/synthetic", nil, "", `{"root_member_id":"synthetic-private-number"}`, 200)
		got, err := s.Get("synthetic")
		if got != nil || err == nil || strings.Contains(err.Error(), "synthetic-private-number") || errors.Unwrap(err) == nil || !strings.Contains(errors.Unwrap(err).Error(), "synthetic-private-number") {
			t.Fatal("decoding message or original cause not preserved safely")
		}
	})
	t.Run("decoding error type", func(t *testing.T) {
		s, _ := facilityFixture(t, "GET", endpoint+"/synthetic", nil, "", `[]`, 200)
		_, err := s.Get("synthetic")
		var cause *json.UnmarshalTypeError
		if !errors.As(err, &cause) {
			t.Fatal("decoding error type lost")
		}
	})
	t.Run("transport", func(t *testing.T) {
		s := NewServiceWithOptions("synthetic-secret", time.Second, "https://facilities.invalid/modules")
		cause := facilityTimeout{}
		calls := 0
		s.Client.Client.Transport = facilityTransport(func(*http.Request) (*http.Response, error) {
			calls++
			return nil, cause
		})
		got, err := s.Get("synthetic")
		var timeout interface{ Timeout() bool }
		if got != nil || !errors.Is(err, cause) || !errors.As(err, &timeout) || !timeout.Timeout() || calls != 1 || strings.Contains(err.Error(), "synthetic-secret") || strings.Contains(err.Error(), "api_key") {
			t.Fatal("transport cause, timeout, or safe message lost")
		}
	})
}

func TestFacilitiesValidation(t *testing.T) {
	s := NewService("synthetic-key")
	s.Client.Client.Transport = facilityTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("invalid input reached transport")
		return nil, errors.New("unexpected request")
	})
	for _, id := range []string{"", " ", ".", ".."} {
		if _, err := s.Get(id); err == nil {
			t.Fatal("invalid get ID accepted")
		}
		if _, err := s.Delete(id); err == nil {
			t.Fatal("invalid delete ID accepted")
		}
		if _, err := s.Update(id, &UpdateRequest{}); err == nil {
			t.Fatal("invalid update ID accepted")
		}
	}
	for _, id := range []int64{0, -1} {
		if _, err := s.GetType(id); err == nil {
			t.Fatal("invalid type ID accepted")
		}
	}
	if _, err := s.Update("synthetic", nil); err == nil {
		t.Fatal("nil update accepted")
	}
	invalid := json.Number("synthetic-private-number")
	if _, err := s.Update("synthetic", &UpdateRequest{Coordinates: &Coordinates{Lat: &invalid}}); err == nil || strings.Contains(err.Error(), string(invalid)) || errors.Unwrap(err) == nil {
		t.Fatal("invalid JSON number reached transport or unsafe error")
	}
	s.Client.APIKey = ""
	if _, err := s.ListTypes(); err == nil {
		t.Fatal("empty API key accepted")
	}
	if NewService("synthetic-key").Client.Client == NewService("synthetic-key").Client.Client {
		t.Fatal("constructors unexpectedly share clients")
	}
}
