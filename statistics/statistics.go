package statistics

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

// BaseURL is the published OA statistics host.
const BaseURL = "https://oa.route4me.com"

// Service reads OA statistics using api_key query authentication. Other schema
// authentication modes are not selected automatically.
type Service struct {
	Client *route4me.Client
}

// NewService selects the published host and default timeout without requests.
func NewService(apiKey string) *Service {
	return NewServiceWithOptions(apiKey, route4me.DefaultTimeout, BaseURL)
}

// NewServiceWithOptions selects a custom host and timeout without requests.
func NewServiceWithOptions(apiKey string, timeout time.Duration, baseURL string) *Service {
	return &Service{Client: route4me.NewClientWithOptions(apiKey, timeout, baseURL)}
}

// Query contains the two required integer bounds. Both are always sent, including
// zero. Optional strings are omitted when nil; pointers preserve explicit empty
// values. The server interprets the bounds and filters; no window, group period,
// time conversion, sorting or missing buckets are inferred by the client.
type Query struct {
	FromTS      int64
	TrimTS      int64
	GroupPeriod *string
	FilterName  *string
	FilterValue *string
}

// DepotQuery adds the two string filters specific to detected-depot counts.
// Distinct is a string in the published schema, not a boolean flag.
type DepotQuery struct {
	Query
	Distinct   *string
	GroupField *string
}

// RouteQuery adds the algorithm_type string filter specific to created routes.
type RouteQuery struct {
	Query
	AlgorithmType *string
}

// Count preserves a bucket's time label and exact counter. Nil values represent
// missing or null fields, separately from empty time labels or a zero count.
type Count struct {
	Time    *string      `json:"time"`
	Counter *json.Number `json:"counter"`
}

// Response retains ordered data, the entire response and HTTP metadata. Raw
// preserves unknown fields and partial bytes on read failures. Data is assigned
// only after successful object decoding; missing/null data stays nil and []
// stays non-nil. A 2xx response still needs a valid JSON object. Other statuses
// return this response with route4me.InvalidStatusCode. No links are followed.
type Response struct {
	Data       []Count
	Raw        json.RawMessage
	StatusCode int
	Header     http.Header
}

// GetGPSTracksReceived reads /statistics/gps-track/received/count-grouped.
func (s *Service) GetGPSTracksReceived(query *Query) (*Response, error) {
	return s.get("gps-track/received", query, nil)
}

// GetAnalysesCreated reads /statistics/analysis-session/created/count-grouped.
func (s *Service) GetAnalysesCreated(query *Query) (*Response, error) {
	return s.get("analysis-session/created", query, nil)
}

// GetDepotsDetected reads /statistics/depot/detected/count-grouped.
func (s *Service) GetDepotsDetected(query *DepotQuery) (*Response, error) {
	if query == nil {
		return nil, errQueryRequired
	}
	values := url.Values{}
	setString(values, "distinct", query.Distinct)
	setString(values, "group_field", query.GroupField)
	return s.get("depot/detected", &query.Query, values)
}

// GetRoutesCreated reads /statistics/route/created/count-grouped.
func (s *Service) GetRoutesCreated(query *RouteQuery) (*Response, error) {
	if query == nil {
		return nil, errQueryRequired
	}
	values := url.Values{}
	setString(values, "algorithm_type", query.AlgorithmType)
	return s.get("route/created", &query.Query, values)
}

// GetRouteDestinationsCreated reads /statistics/route-destination/created/count-grouped.
func (s *Service) GetRouteDestinationsCreated(query *Query) (*Response, error) {
	return s.get("route-destination/created", query, nil)
}

// GetStopsDetected reads /statistics/stop/detected/count-grouped.
func (s *Service) GetStopsDetected(query *Query) (*Response, error) {
	return s.get("stop/detected", query, nil)
}

// GetTelematicsConnectionsCreated reads the published singular
// /statistics/telematic-connection/created/count-grouped path.
func (s *Service) GetTelematicsConnectionsCreated(query *Query) (*Response, error) {
	return s.get("telematic-connection/created", query, nil)
}

var errQueryRequired = errors.New("statistics: explicit query bounds are required")

func setString(values url.Values, key string, value *string) {
	if value != nil {
		values.Set(key, *value)
	}
}

type requestError struct{ cause error }

func (err *requestError) Error() string { return "statistics: request failed" }
func (err *requestError) Unwrap() error { return err.cause }
func (err *requestError) Timeout() bool {
	var timeout interface{ Timeout() bool }
	return errors.As(err.cause, &timeout) && timeout.Timeout()
}

func (s *Service) get(resource string, query *Query, values url.Values) (*Response, error) {
	if query == nil {
		return nil, errQueryRequired
	}
	if s.Client.APIKey == "" {
		return nil, errors.New("statistics: an OA API key is required")
	}
	if values == nil {
		values = url.Values{}
	}
	values.Set("api_key", s.Client.APIKey)
	values.Set("from_ts", strconv.FormatInt(query.FromTS, 10))
	values.Set("trim_ts", strconv.FormatInt(query.TrimTS, 10))
	setString(values, "group_period", query.GroupPeriod)
	setString(values, "filter_name", query.FilterName)
	setString(values, "filter_value", query.FilterValue)
	request, err := http.NewRequest(http.MethodGet, s.Client.BaseURL+"/api/v1/statistics/"+resource+"/count-grouped", nil)
	if err != nil {
		return nil, &requestError{cause: err}
	}
	request.URL.RawQuery = values.Encode()
	request.Header.Set("Accept", "application/json")
	client := *s.Client.Client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(request)
	if err != nil {
		return nil, &requestError{cause: err}
	}
	defer response.Body.Close()
	result := &Response{StatusCode: response.StatusCode, Header: response.Header.Clone()}
	result.Raw, err = io.ReadAll(response.Body)
	if err != nil {
		return result, &requestError{cause: err}
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return result, route4me.InvalidStatusCode
	}
	var decoded *struct {
		Data []Count `json:"data"`
	}
	if err := json.Unmarshal(result.Raw, &decoded); err != nil {
		return result, &requestError{cause: err}
	}
	if decoded == nil {
		return result, errors.New("statistics: expected a JSON object")
	}
	result.Data = decoded.Data
	return result, nil
}
