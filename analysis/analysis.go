package analysis

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

// BaseURL is the published OA Analysis API host.
const BaseURL = "https://oa.route4me.com"

const endpoint = "/api/v1/analysis"
const spreadsheetAccept = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

// Service reads existing OA analysis data and reports. Construction performs
// no authentication exchange, analysis computation or other network request.
type Service struct {
	Client *route4me.Client
}

// NewService selects the default OA host and HTTP timeout.
func NewService(apiKey string) *Service {
	return NewServiceWithOptions(apiKey, route4me.DefaultTimeout, BaseURL)
}

// NewServiceWithOptions selects a custom host and timeout.
func NewServiceWithOptions(apiKey string, timeout time.Duration, baseURL string) *Service {
	return &Service{Client: route4me.NewClientWithOptions(apiKey, timeout, baseURL)}
}

// SummaryOptions selects the published integer show_* query fields. Nil omits
// a field; a non-nil zero is explicit. Values must be decimal JSON integer
// tokens, with no width limit. No boolean conversion or value bounds are added.
type SummaryOptions struct {
	ShowSavings                 *json.Number
	ShowBusinessSummary         *json.Number
	ShowLocationAnalysisSummary *json.Number
	ShowLocationAnalysis        *json.Number
	ShowDetailedRoutesAnalysis  *json.Number
}

// SummaryRangeOptions adds the optional from_ts and trim_ts fields published
// for member and original-route summaries. No units, conversion, ordering rule
// or default time range is inferred.
type SummaryRangeOptions struct {
	SummaryOptions
	FromTS *json.Number
	TrimTS *json.Number
}

// MonitoringQuery supplies all four fields required by the monitoring schema.
// Zero is a valid explicit value; empty json.Number values are rejected.
type MonitoringQuery struct {
	Start  json.Number
	Length json.Number
	TSFrom json.Number
	TSTo   json.Number
}

// ReportDownloadQuery supplies the required report-download query fields.
// Format is sent exactly as supplied, including an explicit empty string; the
// published schema gives no enum or default. No format allowlist is inferred.
type ReportDownloadQuery struct {
	MemberID json.Number
	FromTS   json.Number
	TrimTS   json.Number
	Format   string
}

// Response retains the actual HTTP status, copied headers and unchanged body.
// JSON reports and spreadsheet downloads use the same response container; no
// JSON envelope, file format or application success is inferred. A 2xx status
// means HTTP success only. Other statuses return the response with
// route4me.InvalidStatusCode. Read errors retain partial bytes and their cause.
// Response bodies and headers may contain account data and should not be logged.
type Response struct {
	StatusCode int
	Header     http.Header
	Body       []byte
}

// GetReport reads an existing report by its opaque ID. It implements the
// api_key-query request published in both cURL variants, without a token exchange.
func (s *Service) GetReport(reportID string, options *SummaryOptions) (*Response, error) {
	path, err := idPath(endpoint+"/report/", reportID)
	if err != nil {
		return nil, err
	}
	query, err := summaryQuery(options)
	if err != nil {
		return nil, err
	}
	return s.read(path, query, "application/json")
}

// GetMemberSummary reads the member's analysis summary. Member IDs retain their
// full integer width. Nil options omit all optional fields, including time bounds.
func (s *Service) GetMemberSummary(memberID json.Number, options *SummaryRangeOptions) (*Response, error) {
	query, err := rangeQuery(options)
	if err != nil {
		return nil, err
	}
	member, err := integerText(memberID)
	if err != nil {
		return nil, err
	}
	query.Set("member_id", member)
	return s.read(endpoint+"/summary", query, "application/json")
}

// GetOriginalRouteSummary reads the original route's summary using the published
// api_key-query variant. The route ID is escaped as one path segment.
func (s *Service) GetOriginalRouteSummary(routeID string, options *SummaryRangeOptions) (*Response, error) {
	path, err := idPath(endpoint+"/summary/", routeID)
	if err != nil {
		return nil, err
	}
	query, err := rangeQuery(options)
	if err != nil {
		return nil, err
	}
	return s.read(path, query, "application/json")
}

// GetAnalyzedRouteSummary reads a specific analyzed route's summary, separately
// from the original-route summary and the routes-comparison download.
func (s *Service) GetAnalyzedRouteSummary(routeID string, options *SummaryOptions) (*Response, error) {
	path, err := idPath(endpoint+"/route/", routeID)
	if err != nil {
		return nil, err
	}
	query, err := summaryQuery(options)
	if err != nil {
		return nil, err
	}
	return s.read(path, query, "application/json")
}

// GetMonitoring retrieves one monitoring response for the supplied pagination
// and timestamp fields. It does not poll, page automatically or start analysis.
func (s *Service) GetMonitoring(input *MonitoringQuery) (*Response, error) {
	if input == nil {
		return nil, errors.New("analysis: a monitoring query is required")
	}
	query := url.Values{}
	if err := addIntegers(query, map[string]*json.Number{
		"start": &input.Start, "length": &input.Length,
		"ts_from": &input.TSFrom, "ts_to": &input.TSTo,
	}); err != nil {
		return nil, err
	}
	return s.read(endpoint+"/monitoring", query, "application/json")
}

// DownloadReport returns the report-download response bytes and headers, without
// writing a file or following redirects. The published spreadsheet Accept value
// is retained, while the requested format is sent unchanged in the query.
func (s *Service) DownloadReport(input *ReportDownloadQuery) (*Response, error) {
	if input == nil {
		return nil, errors.New("analysis: a report-download query is required")
	}
	query := url.Values{"format": {input.Format}}
	if err := addIntegers(query, map[string]*json.Number{
		"member_id": &input.MemberID, "from_ts": &input.FromTS, "trim_ts": &input.TrimTS,
	}); err != nil {
		return nil, err
	}
	return s.read(endpoint+"/download/report", query, spreadsheetAccept)
}

// DownloadRoutesComparisonReport returns the comparison report bytes. The
// published request places the same analyzed route ID in both the path and the
// analyzed_route_id query field; both values are escaped independently. Format
// is always sent, with no inferred enum or default. No file is written.
func (s *Service) DownloadRoutesComparisonReport(routeID, format string) (*Response, error) {
	path, err := idPath(endpoint+"/routes_comparison/", routeID)
	if err != nil {
		return nil, err
	}
	query := url.Values{"analyzed_route_id": {routeID}, "format": {format}}
	return s.read(path+"/download/report", query, spreadsheetAccept)
}

func summaryQuery(options *SummaryOptions) (url.Values, error) {
	query := url.Values{}
	if options != nil {
		err := addIntegers(query, map[string]*json.Number{
			"show_savings":                   options.ShowSavings,
			"show_business_summary":          options.ShowBusinessSummary,
			"show_location_analysis_summary": options.ShowLocationAnalysisSummary,
			"show_location_analysis":         options.ShowLocationAnalysis,
			"show_detailed_routes_analysis":  options.ShowDetailedRoutesAnalysis,
		})
		if err != nil {
			return nil, err
		}
	}
	return query, nil
}

func rangeQuery(options *SummaryRangeOptions) (url.Values, error) {
	if options == nil {
		return url.Values{}, nil
	}
	query, err := summaryQuery(&options.SummaryOptions)
	if err != nil {
		return nil, err
	}
	if err := addIntegers(query, map[string]*json.Number{"from_ts": options.FromTS, "trim_ts": options.TrimTS}); err != nil {
		return nil, err
	}
	return query, nil
}

func addIntegers(query url.Values, fields map[string]*json.Number) error {
	for name, value := range fields {
		if value == nil {
			continue
		}
		text, err := integerText(*value)
		if err != nil {
			return err
		}
		query.Set(name, text)
	}
	return nil
}

// JSON integer lexical rules preserve width without accepting fractions,
// exponents, leading zeros, whitespace or a leading plus sign.
func integerText(value json.Number) (string, error) {
	text := value.String()
	start := 0
	if len(text) > 0 && text[0] == '-' {
		start = 1
	}
	if start == len(text) || (text[start] == '0' && len(text)-start > 1) {
		return "", errors.New("analysis: expected a decimal integer")
	}
	for i := start; i < len(text); i++ {
		if text[i] < '0' || text[i] > '9' {
			return "", errors.New("analysis: expected a decimal integer")
		}
	}
	return text, nil
}

func idPath(prefix, id string) (string, error) {
	if id == "" || id == "." || id == ".." {
		return "", errors.New("analysis: an ID path segment is required")
	}
	return prefix + url.PathEscape(id), nil
}

type requestError struct{ cause error }

func (err *requestError) Error() string { return "analysis: OA request failed" }
func (err *requestError) Unwrap() error { return err.cause }
func (err *requestError) Timeout() bool {
	var timeout interface{ Timeout() bool }
	return errors.As(err.cause, &timeout) && timeout.Timeout()
}

// Preserve the configured transport and timeout on a private HTTP client copy,
// refuse redirects, and retain the authenticated response without follow-ups.
func (s *Service) read(path string, query url.Values, accept string) (*Response, error) {
	if s.Client.APIKey == "" {
		return nil, errors.New("analysis: an OA API key is required")
	}
	query.Set("api_key", s.Client.APIKey)
	request, err := http.NewRequest(http.MethodGet, s.Client.BaseURL+path, nil)
	if err != nil {
		return nil, &requestError{cause: err}
	}
	request.URL.RawQuery = query.Encode()
	request.Header.Set("Accept", accept)
	client := *s.Client.Client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(request)
	if err != nil {
		return nil, &requestError{cause: err}
	}
	defer response.Body.Close()
	result := &Response{StatusCode: response.StatusCode, Header: response.Header.Clone()}
	result.Body, err = io.ReadAll(response.Body)
	if err != nil {
		return result, &requestError{cause: err}
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return result, route4me.InvalidStatusCode
	}
	return result, nil
}
