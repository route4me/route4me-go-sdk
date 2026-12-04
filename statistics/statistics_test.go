package statistics_test

import (
	"context"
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
	"github.com/route4me/route4me-go-sdk/statistics"
)

type statisticsBody struct {
	io.Reader
	closed bool
}

func (b *statisticsBody) Close() error { b.closed = true; return nil }

type statisticsFixture struct {
	host, path string
	query      url.Values
	header     http.Header
	body       *statisticsBody
	status     int
	cause      error
	calls      int
}

func (f *statisticsFixture) RoundTrip(r *http.Request) (*http.Response, error) {
	f.calls++
	if f.calls != 1 || r.Method != http.MethodGet || r.URL.Scheme != "https" || r.URL.Host != f.host || r.URL.EscapedPath() != f.path || !reflect.DeepEqual(r.URL.Query(), f.query) || r.URL.Fragment != "" {
		panic("unexpected synthetic statistics request")
	}
	if r.Body != nil || r.GetBody != nil || r.ContentLength != 0 || r.Header.Get("Accept") != "application/json" || len(r.Header) != 1 {
		panic("unexpected synthetic statistics headers or body")
	}
	if f.cause != nil {
		return nil, f.cause
	}
	return &http.Response{StatusCode: f.status, Header: f.header, Body: f.body, Request: r}, nil
}

func newStatisticsFixture(resource, response string) (*statistics.Service, *statisticsFixture) {
	f := &statisticsFixture{
		host: "statistics.invalid", path: "/prefix/api/v1/statistics/" + resource + "/count-grouped",
		query:  url.Values{"api_key": {"synthetic +&?=雪"}, "from_ts": {"0"}, "trim_ts": {"0"}},
		header: http.Header{"Content-Type": {"application/json"}, "X-Synthetic": {"one", "two"}},
		body:   &statisticsBody{Reader: strings.NewReader(response)}, status: http.StatusOK,
	}
	s := statistics.NewServiceWithOptions("synthetic +&?=雪", 7*time.Second, "https://statistics.invalid/prefix")
	s.Client.Client.Transport = f
	return s, f
}

var statisticsOperations = []struct {
	resource string
	call     func(*statistics.Service, *statistics.Query) (*statistics.Response, error)
}{
	{"gps-track/received", (*statistics.Service).GetGPSTracksReceived},
	{"analysis-session/created", (*statistics.Service).GetAnalysesCreated},
	{"depot/detected", func(s *statistics.Service, query *statistics.Query) (*statistics.Response, error) {
		if query == nil {
			return s.GetDepotsDetected(nil)
		}
		return s.GetDepotsDetected(&statistics.DepotQuery{Query: *query})
	}},
	{"route/created", func(s *statistics.Service, query *statistics.Query) (*statistics.Response, error) {
		if query == nil {
			return s.GetRoutesCreated(nil)
		}
		return s.GetRoutesCreated(&statistics.RouteQuery{Query: *query})
	}},
	{"route-destination/created", (*statistics.Service).GetRouteDestinationsCreated},
	{"stop/detected", (*statistics.Service).GetStopsDetected},
	{"telematic-connection/created", (*statistics.Service).GetTelematicsConnectionsCreated},
}

func TestOAStatisticsRequests(t *testing.T) {
	for _, operation := range statisticsOperations {
		t.Run(operation.resource, func(t *testing.T) {
			for _, explicit := range []bool{false, true} {
				s, f := newStatisticsFixture(operation.resource, `{"data":[]}`)
				query := &statistics.Query{}
				if explicit {
					empty, escaped := "", "synthetic +&?=/雪"
					query = &statistics.Query{FromTS: -9223372036854775808, TrimTS: 9223372036854775807, GroupPeriod: &empty, FilterName: &escaped, FilterValue: &empty}
					f.query.Set("from_ts", "-9223372036854775808")
					f.query.Set("trim_ts", "9223372036854775807")
					f.query.Set("group_period", "")
					f.query.Set("filter_name", escaped)
					f.query.Set("filter_value", "")
				}
				before := *query
				client := s.Client.Client
				redirects := 0
				client.CheckRedirect = func(*http.Request, []*http.Request) error { redirects++; return nil }
				result, err := operation.call(s, query)
				if err != nil || result == nil || result.Data == nil || len(result.Data) != 0 || f.calls != 1 || !f.body.closed || !reflect.DeepEqual(before, *query) {
					t.Fatal("request, empty response or input ownership changed")
				}
				if s.Client.Client != client || client.Transport != f || client.Timeout != 7*time.Second || s.Client.BaseURL != "https://statistics.invalid/prefix" || s.Client.APIKey != "synthetic +&?=雪" || redirects != 0 || client.CheckRedirect(nil, nil) != nil || redirects != 1 {
					t.Fatal("configured client changed")
				}
			}
		})
	}
	t.Run("depot-only filters", func(t *testing.T) {
		empty, field := "", "synthetic +&?=雪"
		s, f := newStatisticsFixture("depot/detected", `{"data":[]}`)
		f.query.Set("distinct", empty)
		f.query.Set("group_field", field)
		query := &statistics.DepotQuery{Distinct: &empty, GroupField: &field}
		if _, err := s.GetDepotsDetected(query); err != nil || !f.body.closed || *query.Distinct != "" || *query.GroupField != field {
			t.Fatal("depot filters changed")
		}
	})
	t.Run("route-only filter", func(t *testing.T) {
		for _, algorithm := range []string{"", "synthetic +&?=雪"} {
			s, f := newStatisticsFixture("route/created", `{"data":[]}`)
			f.query.Set("algorithm_type", algorithm)
			if _, err := s.GetRoutesCreated(&statistics.RouteQuery{AlgorithmType: &algorithm}); err != nil || !f.body.closed {
				t.Fatal("route filter changed")
			}
		}
	})
	t.Run("default host and independent clients", func(t *testing.T) {
		s := statistics.NewService("synthetic +&?=雪")
		_, f := newStatisticsFixture("gps-track/received", `{"data":[]}`)
		f.host, f.path = "oa.route4me.com", "/api/v1/statistics/gps-track/received/count-grouped"
		s.Client.Client.Transport = f
		if s.Client.BaseURL != statistics.BaseURL || s.Client.Client.Timeout != route4me.DefaultTimeout || s.Client.Client == statistics.NewService("synthetic").Client.Client {
			t.Fatal("constructor defaults or client isolation changed")
		}
		if _, err := s.GetGPSTracksReceived(&statistics.Query{}); err != nil || f.calls != 1 || !f.body.closed {
			t.Fatal("default host request failed")
		}
	})
}

func TestOAStatisticsResponses(t *testing.T) {
	body := `{"data":[{"time":"2000-01-02T03:04:05+07:00","counter":184467440737095516160,"unknown":{"fraction":1.1234567890123456789}},{"time":"","counter":0},{"time":null,"counter":null},{"counter":"9007199254740993"}],"metadata":{"next":"https://never-follow.invalid/"}}`
	for _, operation := range statisticsOperations {
		t.Run(operation.resource, func(t *testing.T) {
			s, f := newStatisticsFixture(operation.resource, body)
			got, err := operation.call(s, &statistics.Query{})
			if err != nil || got == nil || len(got.Data) != 4 || string(got.Raw) != body || got.StatusCode != 200 || !f.body.closed || f.calls != 1 {
				t.Fatal("statistics response failed")
			}
			if *got.Data[0].Time != "2000-01-02T03:04:05+07:00" || got.Data[0].Counter.String() != "184467440737095516160" || *got.Data[1].Time != "" || got.Data[1].Counter.String() != "0" || got.Data[2].Time != nil || got.Data[2].Counter != nil || got.Data[3].Time != nil || got.Data[3].Counter.String() != "9007199254740993" {
				t.Fatal("time labels, order, precision or presence changed")
			}
			f.header["X-Synthetic"][0] = "changed"
			got.Raw[0] = '['
			if got.Header["X-Synthetic"][0] != "one" || got.Data[0].Counter.String() != "184467440737095516160" {
				t.Fatal("response storage is shared")
			}
			for _, empty := range []string{`{}`, `{"data":null}`, `{"data":[]}`} {
				s, f := newStatisticsFixture(operation.resource, empty)
				got, err := operation.call(s, &statistics.Query{})
				if err != nil || got == nil || (got.Data != nil) != (empty == `{"data":[]}`) || string(got.Raw) != empty || !f.body.closed {
					t.Fatal("empty and null data distinction changed")
				}
			}
		})
	}
}

type statisticsReadError struct{ cause error }

func (r statisticsReadError) Read([]byte) (int, error) { return 0, r.cause }

func TestOAStatisticsErrors(t *testing.T) {
	for _, operation := range statisticsOperations {
		t.Run(operation.resource, func(t *testing.T) {
			for _, status := range []int{200, 201, 299, 302, 307, 308, 400, 401, 500} {
				s, f := newStatisticsFixture(operation.resource, `{"data":[]}`)
				f.status = status
				f.header.Set("Location", "https://never-follow.invalid/")
				got, err := operation.call(s, &statistics.Query{})
				if (err == nil) != (status < 300) || (err != nil && !errors.Is(err, route4me.InvalidStatusCode)) || got == nil || got.StatusCode != status || string(got.Raw) != `{"data":[]}` || got.Header.Get("Location") != "https://never-follow.invalid/" || f.calls != 1 || !f.body.closed {
					t.Fatalf("HTTP status or redirect handling changed for %d", status)
				}
			}
			for _, body := range []string{"", "null", "[]", "true", "{", "{} trailing", `{"data":{}}`, `{"data":[{"time":1}]}`, `{"data":[{"counter":"synthetic-private-number"}]}`} {
				s, f := newStatisticsFixture(operation.resource, body)
				got, err := operation.call(s, &statistics.Query{})
				if err == nil || got == nil || got.Data != nil || string(got.Raw) != body || strings.Contains(err.Error(), "synthetic-private-number") || f.calls != 1 || !f.body.closed {
					t.Fatal("invalid response accepted, raw bytes lost or unsafe error")
				}
			}
			for _, status := range []int{200, 500} {
				s, f := newStatisticsFixture(operation.resource, "")
				cause := errors.New("synthetic-private-read-error")
				f.status = status
				f.body.Reader = io.MultiReader(strings.NewReader("partial"), statisticsReadError{cause})
				got, err := operation.call(s, &statistics.Query{})
				if !errors.Is(err, cause) || errors.Is(err, route4me.InvalidStatusCode) || got == nil || string(got.Raw) != "partial" || got.StatusCode != status || !f.body.closed || strings.Contains(err.Error(), cause.Error()) {
					t.Fatal("partial read error precedence, privacy or bytes lost")
				}
			}
			s, f := newStatisticsFixture(operation.resource, "")
			f.cause = context.DeadlineExceeded
			got, err := operation.call(s, &statistics.Query{})
			var timeout interface{ Timeout() bool }
			var requestError *url.Error
			if got != nil || !errors.Is(err, context.DeadlineExceeded) || !errors.As(err, &timeout) || !timeout.Timeout() || !errors.As(err, &requestError) || f.calls != 1 || strings.Contains(err.Error(), "api_key") || strings.Contains(err.Error(), "synthetic") {
				t.Fatal("transport cause, timeout or safe message lost")
			}
		})
	}
	t.Run("decode cause type", func(t *testing.T) {
		s, _ := newStatisticsFixture("gps-track/received", `{"data":{}}`)
		_, err := s.GetGPSTracksReceived(&statistics.Query{})
		var cause *json.UnmarshalTypeError
		if !errors.As(err, &cause) {
			t.Fatal("decoding error type lost")
		}
	})
}

func TestOAStatisticsValidation(t *testing.T) {
	for _, operation := range statisticsOperations {
		t.Run(operation.resource, func(t *testing.T) {
			s, f := newStatisticsFixture(operation.resource, "")
			if got, err := operation.call(s, nil); got != nil || err == nil || f.calls != 0 {
				t.Fatal("missing query reached transport")
			}
			s.Client.APIKey = ""
			if got, err := operation.call(s, &statistics.Query{}); got != nil || err == nil || f.calls != 0 {
				t.Fatal("missing API key reached transport")
			}
			s.Client.APIKey = "synthetic"
			s.Client.BaseURL = "://synthetic-private-host"
			if got, err := operation.call(s, &statistics.Query{}); got != nil || err == nil || f.calls != 0 || errors.Unwrap(err) == nil || strings.Contains(err.Error(), "synthetic") {
				t.Fatal("invalid host reached transport or appeared in the error")
			}
		})
	}
}

func exampleStatistics(resource string, call func(*statistics.Service) (*statistics.Response, error)) {
	// This fixture constructs the public service and never delegates to a network.
	s, f := newStatisticsFixture(resource, `{"data":[{"time":"synthetic-bucket","counter":2}]}`)
	f.query.Set("from_ts", "1")
	f.query.Set("trim_ts", "2")
	result, err := call(s)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(*result.Data[0].Time, result.Data[0].Counter)
}

func ExampleService_GetGPSTracksReceived() {
	exampleStatistics("gps-track/received", func(s *statistics.Service) (*statistics.Response, error) {
		return s.GetGPSTracksReceived(&statistics.Query{FromTS: 1, TrimTS: 2})
	})
	// Output: synthetic-bucket 2
}

func ExampleService_GetAnalysesCreated() {
	exampleStatistics("analysis-session/created", func(s *statistics.Service) (*statistics.Response, error) {
		return s.GetAnalysesCreated(&statistics.Query{FromTS: 1, TrimTS: 2})
	})
	// Output: synthetic-bucket 2
}

func ExampleService_GetDepotsDetected() {
	exampleStatistics("depot/detected", func(s *statistics.Service) (*statistics.Response, error) {
		return s.GetDepotsDetected(&statistics.DepotQuery{Query: statistics.Query{FromTS: 1, TrimTS: 2}})
	})
	// Output: synthetic-bucket 2
}

func ExampleService_GetRoutesCreated() {
	exampleStatistics("route/created", func(s *statistics.Service) (*statistics.Response, error) {
		return s.GetRoutesCreated(&statistics.RouteQuery{Query: statistics.Query{FromTS: 1, TrimTS: 2}})
	})
	// Output: synthetic-bucket 2
}

func ExampleService_GetRouteDestinationsCreated() {
	exampleStatistics("route-destination/created", func(s *statistics.Service) (*statistics.Response, error) {
		return s.GetRouteDestinationsCreated(&statistics.Query{FromTS: 1, TrimTS: 2})
	})
	// Output: synthetic-bucket 2
}

func ExampleService_GetStopsDetected() {
	exampleStatistics("stop/detected", func(s *statistics.Service) (*statistics.Response, error) {
		return s.GetStopsDetected(&statistics.Query{FromTS: 1, TrimTS: 2})
	})
	// Output: synthetic-bucket 2
}

func ExampleService_GetTelematicsConnectionsCreated() {
	exampleStatistics("telematic-connection/created", func(s *statistics.Service) (*statistics.Response, error) {
		return s.GetTelematicsConnectionsCreated(&statistics.Query{FromTS: 1, TrimTS: 2})
	})
	// Output: synthetic-bucket 2
}
