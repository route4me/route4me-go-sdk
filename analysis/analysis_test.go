package analysis_test

import (
	"bytes"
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
	"github.com/route4me/route4me-go-sdk/analysis"
)

const spreadsheet = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

type transportFunc func(*http.Request) (*http.Response, error)

func (transport transportFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

type responseBody struct {
	io.Reader
	closed int
}

func (body *responseBody) Close() error { body.closed++; return nil }

type operation struct {
	name, path, accept string
	query              url.Values
	call               func(*analysis.Service) (*analysis.Response, error)
}

func operations() []operation {
	return []operation{
		{"report", "/api/v1/analysis/report/report", "application/json", nil, func(s *analysis.Service) (*analysis.Response, error) { return s.GetReport("report", nil) }},
		{"member", "/api/v1/analysis/summary", "application/json", url.Values{"member_id": {"0"}}, func(s *analysis.Service) (*analysis.Response, error) { return s.GetMemberSummary("0", nil) }},
		{"original", "/api/v1/analysis/summary/route", "application/json", nil, func(s *analysis.Service) (*analysis.Response, error) { return s.GetOriginalRouteSummary("route", nil) }},
		{"analyzed", "/api/v1/analysis/route/route", "application/json", nil, func(s *analysis.Service) (*analysis.Response, error) { return s.GetAnalyzedRouteSummary("route", nil) }},
		{"monitoring", "/api/v1/analysis/monitoring", "application/json", url.Values{"start": {"0"}, "length": {"0"}, "ts_from": {"0"}, "ts_to": {"0"}}, func(s *analysis.Service) (*analysis.Response, error) {
			return s.GetMonitoring(&analysis.MonitoringQuery{Start: "0", Length: "0", TSFrom: "0", TSTo: "0"})
		}},
		{"download", "/api/v1/analysis/download/report", spreadsheet, url.Values{"member_id": {"0"}, "from_ts": {"0"}, "trim_ts": {"0"}, "format": {""}}, func(s *analysis.Service) (*analysis.Response, error) {
			return s.DownloadReport(&analysis.ReportDownloadQuery{MemberID: "0", FromTS: "0", TrimTS: "0"})
		}},
		{"comparison", "/api/v1/analysis/routes_comparison/route/download/report", spreadsheet, url.Values{"analyzed_route_id": {"route"}, "format": {""}}, func(s *analysis.Service) (*analysis.Response, error) {
			return s.DownloadRoutesComparisonReport("route", "")
		}},
	}
}

type fixture struct {
	service *analysis.Service
	calls   int
	body    *responseBody
	header  http.Header
	err     error
}

// Every call is handled in memory. Unexpected requests fail without delegation.
func newFixture(baseURL string, op operation, status int, data []byte) *fixture {
	const apiKey = "synthetic +&? key"
	f := &fixture{body: &responseBody{Reader: bytes.NewReader(data)}, header: http.Header{"X-Synthetic": {"first", "second"}}}
	if baseURL == "" {
		f.service = analysis.NewService(apiKey)
		baseURL = analysis.BaseURL
	} else {
		f.service = analysis.NewServiceWithOptions(apiKey, 9*time.Second, baseURL)
	}
	expected, err := url.Parse(baseURL)
	if err != nil {
		panic(err)
	}
	wantQuery := url.Values{"api_key": {apiKey}}
	for key, values := range op.query {
		wantQuery[key] = append([]string(nil), values...)
	}
	f.service.Client.Client.Transport = transportFunc(func(request *http.Request) (*http.Response, error) {
		f.calls++
		if f.calls != 1 || request.Method != http.MethodGet || request.Body != nil || request.ContentLength != 0 ||
			request.URL.Scheme != expected.Scheme || request.URL.Host != expected.Host || request.URL.EscapedPath() != expected.EscapedPath()+op.path ||
			!reflect.DeepEqual(request.URL.Query(), wantQuery) || request.Header.Get("Accept") != op.accept ||
			request.Header.Get("Authorization") != "" || request.Header.Get("x-auth-token") != "" || request.Header.Get("Content-Type") != "" {
			return nil, errors.New("unexpected analysis request")
		}
		if f.err != nil {
			return nil, f.err
		}
		return &http.Response{StatusCode: status, Header: f.header, Body: f.body, Request: request}, nil
	})
	return f
}

func TestOAAnalysisRequests(t *testing.T) {
	zero, negativeZero, large := json.Number("0"), json.Number("-0"), json.Number("1844674407370955161600000")
	flags := analysis.SummaryOptions{ShowSavings: &zero, ShowBusinessSummary: &negativeZero, ShowLocationAnalysisSummary: &large, ShowLocationAnalysis: &zero, ShowDetailedRoutesAnalysis: &zero}
	flagQuery := url.Values{"show_savings": {"0"}, "show_business_summary": {"-0"}, "show_location_analysis_summary": {large.String()}, "show_location_analysis": {"0"}, "show_detailed_routes_analysis": {"0"}}
	rangeOptions := analysis.SummaryRangeOptions{SummaryOptions: flags, FromTS: &large, TrimTS: &zero}
	rangeQuery := url.Values{}
	for key, values := range flagQuery {
		rangeQuery[key] = append([]string(nil), values...)
	}
	rangeQuery.Set("from_ts", large.String())
	rangeQuery.Set("trim_ts", "0")
	memberQuery := url.Values{}
	for key, values := range rangeQuery {
		memberQuery[key] = append([]string(nil), values...)
	}
	memberQuery.Set("member_id", large.String())
	id := "route /?#%+"
	pathID := "route%20%2F%3F%23%25+"
	cases := append(operations(), []operation{
		{"report-flags", "/api/v1/analysis/report/" + pathID, "application/json", flagQuery, func(s *analysis.Service) (*analysis.Response, error) { return s.GetReport(id, &flags) }},
		{"member-range", "/api/v1/analysis/summary", "application/json", memberQuery, func(s *analysis.Service) (*analysis.Response, error) { return s.GetMemberSummary(large, &rangeOptions) }},
		{"original-range", "/api/v1/analysis/summary/" + pathID, "application/json", rangeQuery, func(s *analysis.Service) (*analysis.Response, error) {
			return s.GetOriginalRouteSummary(id, &rangeOptions)
		}},
		{"analyzed-flags", "/api/v1/analysis/route/" + pathID, "application/json", flagQuery, func(s *analysis.Service) (*analysis.Response, error) { return s.GetAnalyzedRouteSummary(id, &flags) }},
		{"monitoring-wide", "/api/v1/analysis/monitoring", "application/json", url.Values{"start": {"-0"}, "length": {large.String()}, "ts_from": {large.String()}, "ts_to": {"-1"}}, func(s *analysis.Service) (*analysis.Response, error) {
			return s.GetMonitoring(&analysis.MonitoringQuery{Start: negativeZero, Length: large, TSFrom: large, TSTo: "-1"})
		}},
		{"download-wide", "/api/v1/analysis/download/report", spreadsheet, url.Values{"member_id": {large.String()}, "from_ts": {"-1"}, "trim_ts": {"0"}, "format": {"format +&?"}}, func(s *analysis.Service) (*analysis.Response, error) {
			return s.DownloadReport(&analysis.ReportDownloadQuery{MemberID: large, FromTS: "-1", TrimTS: zero, Format: "format +&?"})
		}},
		{"comparison-escaped", "/api/v1/analysis/routes_comparison/" + pathID + "/download/report", spreadsheet, url.Values{"analyzed_route_id": {id}, "format": {"format +&?"}}, func(s *analysis.Service) (*analysis.Response, error) {
			return s.DownloadRoutesComparisonReport(id, "format +&?")
		}},
		{"empty-options", "/api/v1/analysis/report/report", "application/json", nil, func(s *analysis.Service) (*analysis.Response, error) {
			return s.GetReport("report", &analysis.SummaryOptions{})
		}},
		{"empty-range", "/api/v1/analysis/summary/route", "application/json", nil, func(s *analysis.Service) (*analysis.Response, error) {
			return s.GetOriginalRouteSummary("route", &analysis.SummaryRangeOptions{})
		}},
	}...)
	for _, baseURL := range []string{"", "https://example.invalid/custom"} {
		for _, op := range cases {
			t.Run(op.name+baseURL, func(t *testing.T) {
				f := newFixture(baseURL, op, 200, []byte(`{"synthetic":true}`))
				client, transport := f.service.Client.Client, f.service.Client.Client.Transport
				client.CheckRedirect = func(*http.Request, []*http.Request) error { return nil }
				redirectPolicy := reflect.ValueOf(client.CheckRedirect).Pointer()
				result, err := op.call(f.service)
				if err != nil || result == nil || string(result.Body) != `{"synthetic":true}` || f.calls != 1 || f.body.closed != 1 {
					t.Fatalf("request failed: %v", err)
				}
				wantTimeout := 9 * time.Second
				if baseURL == "" {
					wantTimeout = route4me.DefaultTimeout
				}
				if f.service.Client.Client != client || client.Timeout != wantTimeout || reflect.ValueOf(client.Transport).Pointer() != reflect.ValueOf(transport).Pointer() || reflect.ValueOf(client.CheckRedirect).Pointer() != redirectPolicy {
					t.Fatal("configured client changed")
				}
			})
		}
	}
	if zero != "0" || negativeZero != "-0" || large != "1844674407370955161600000" || flags.ShowSavings != &zero || rangeOptions.FromTS != &large {
		t.Fatal("caller inputs changed")
	}
}

func TestOAAnalysisResponses(t *testing.T) {
	for _, op := range operations() {
		for i, data := range [][]byte{nil, []byte(`{"metadata":{"exact":1844674407370955161600000}}`), []byte(`{"data":[],"recordsTotal":0}`), []byte("opaque response"), {0x50, 0x4b, 0, 0xff, 0x80}} {
			t.Run(fmt.Sprintf("%s/%d", op.name, i), func(t *testing.T) {
				f := newFixture("https://example.invalid", op, 200, data)
				f.header.Set("Content-Disposition", "attachment; filename=synthetic.xlsx")
				result, err := op.call(f.service)
				if err != nil || result == nil || result.StatusCode != 200 || !bytes.Equal(result.Body, data) || !reflect.DeepEqual(result.Header, f.header) || f.calls != 1 || f.body.closed != 1 {
					t.Fatalf("response changed: %v", err)
				}
				f.header["X-Synthetic"][0] = "changed"
				if result.Header["X-Synthetic"][0] != "first" {
					t.Fatal("response headers alias transport")
				}
				if len(data) > 0 {
					first := result.Body[0]
					data[0] ^= 0xff
					if result.Body[0] != first {
						t.Fatal("response bytes alias transport input")
					}
				}
			})
		}
	}
}

type failedReader struct {
	data []byte
	err  error
}

func (reader *failedReader) Read(p []byte) (int, error) {
	n := copy(p, reader.data)
	reader.data = reader.data[n:]
	return n, reader.err
}

func TestOAAnalysisStatusAndErrors(t *testing.T) {
	for _, op := range operations() {
		for _, status := range []int{200, 201, 299, 302, 400, 500} {
			t.Run(fmt.Sprintf("%s/status-%d", op.name, status), func(t *testing.T) {
				f := newFixture("https://example.invalid", op, status, []byte("synthetic body"))
				f.header.Set("Location", "https://example.invalid/never-follow")
				result, err := op.call(f.service)
				if result == nil || result.StatusCode != status || string(result.Body) != "synthetic body" || result.Header.Get("Location") == "" || f.calls != 1 || f.body.closed != 1 {
					t.Fatal("status response lost")
				}
				if status < 300 && err != nil || status >= 300 && !errors.Is(err, route4me.InvalidStatusCode) {
					t.Fatalf("unexpected status error: %v", err)
				}
			})
		}
		for _, status := range []int{200, 500} {
			t.Run(fmt.Sprintf("%s/read-%d", op.name, status), func(t *testing.T) {
				cause := errors.New("synthetic private read cause")
				f := newFixture("https://example.invalid", op, status, nil)
				f.body.Reader = &failedReader{data: []byte("partial"), err: cause}
				result, err := op.call(f.service)
				if result == nil || result.StatusCode != status || string(result.Body) != "partial" || result.Header.Get("X-Synthetic") == "" || !errors.Is(err, cause) || errors.Is(err, route4me.InvalidStatusCode) || strings.Contains(err.Error(), "private") || f.calls != 1 || f.body.closed != 1 {
					t.Fatal("partial read/error lost")
				}
			})
		}
		t.Run(op.name+"/transport", func(t *testing.T) {
			f := newFixture("https://example.invalid", op, 200, nil)
			f.err = context.DeadlineExceeded
			result, err := op.call(f.service)
			var urlError *url.Error
			var timeout interface{ Timeout() bool }
			if result != nil || !errors.Is(err, context.DeadlineExceeded) || !errors.As(err, &urlError) || !errors.As(err, &timeout) || !timeout.Timeout() || strings.Contains(err.Error(), "api_key") || strings.Contains(err.Error(), "synthetic") || f.calls != 1 {
				t.Fatal("transport error behavior changed")
			}
		})
	}
}

func TestOAAnalysisValidation(t *testing.T) {
	for _, value := range []json.Number{"", "-", "01", "-01", "+1", "1.0", "1e2", " 1", "1 ", "١", "secret-invalid"} {
		calls := []func(*analysis.Service) (*analysis.Response, error){
			func(s *analysis.Service) (*analysis.Response, error) { return s.GetMemberSummary(value, nil) },
			func(s *analysis.Service) (*analysis.Response, error) {
				return s.GetReport("report", &analysis.SummaryOptions{ShowSavings: &value})
			},
			func(s *analysis.Service) (*analysis.Response, error) {
				return s.GetAnalyzedRouteSummary("route", &analysis.SummaryOptions{ShowBusinessSummary: &value})
			},
			func(s *analysis.Service) (*analysis.Response, error) {
				return s.GetOriginalRouteSummary("route", &analysis.SummaryRangeOptions{FromTS: &value})
			},
			func(s *analysis.Service) (*analysis.Response, error) {
				return s.GetMonitoring(&analysis.MonitoringQuery{Start: value, Length: "0", TSFrom: "0", TSTo: "0"})
			},
			func(s *analysis.Service) (*analysis.Response, error) {
				return s.DownloadReport(&analysis.ReportDownloadQuery{MemberID: "0", FromTS: "0", TrimTS: value})
			},
		}
		for i, call := range calls {
			t.Run(fmt.Sprintf("integer/%q/%d", value, i), func(t *testing.T) {
				f := newFixture("https://example.invalid", operations()[0], 200, nil)
				result, err := call(f.service)
				if result != nil || err == nil || f.calls != 0 || strings.Contains(err.Error(), "secret-invalid") {
					t.Fatal("invalid integer reached transport or leaked its value")
				}
			})
		}
	}
	for _, id := range []string{"", ".", ".."} {
		for _, call := range []func(*analysis.Service) (*analysis.Response, error){
			func(s *analysis.Service) (*analysis.Response, error) { return s.GetReport(id, nil) },
			func(s *analysis.Service) (*analysis.Response, error) { return s.GetOriginalRouteSummary(id, nil) },
			func(s *analysis.Service) (*analysis.Response, error) { return s.GetAnalyzedRouteSummary(id, nil) },
			func(s *analysis.Service) (*analysis.Response, error) { return s.DownloadRoutesComparisonReport(id, "") },
		} {
			f := newFixture("https://example.invalid", operations()[0], 200, nil)
			if result, err := call(f.service); result != nil || err == nil || f.calls != 0 {
				t.Fatal("invalid path ID reached transport")
			}
		}
	}
	for _, call := range []func(*analysis.Service) (*analysis.Response, error){
		func(s *analysis.Service) (*analysis.Response, error) { return s.GetMonitoring(nil) },
		func(s *analysis.Service) (*analysis.Response, error) { return s.DownloadReport(nil) },
	} {
		f := newFixture("https://example.invalid", operations()[0], 200, nil)
		if result, err := call(f.service); result != nil || err == nil || f.calls != 0 {
			t.Fatal("nil required query reached transport")
		}
	}
	for _, op := range operations() {
		for _, badBase := range []bool{false, true} {
			f := newFixture("https://example.invalid", op, 200, nil)
			if badBase {
				f.service.Client.BaseURL = "://invalid"
			} else {
				f.service.Client.APIKey = ""
			}
			if result, err := op.call(f.service); result != nil || err == nil || f.calls != 0 {
				t.Fatal("invalid configuration reached transport")
			}
		}
	}
}
