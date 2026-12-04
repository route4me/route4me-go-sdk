package driverreviews

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

// BaseURL includes the modules prefix of the published driver-review host.
const BaseURL = "https://wh.route4me.com/modules"

const endpoint = "/api/v5.0/driver-reviews"

// Service provides driver-review and review-settings operations.
type Service struct {
	Client *route4me.Client
}

// NewService configures the published host without making a request.
func NewService(apiKey string) *Service {
	return NewServiceWithOptions(apiKey, route4me.DefaultTimeout, BaseURL)
}

// NewServiceWithOptions selects the base URL and timeout. The base URL should
// include any desired prefix, such as /modules on the published WH host.
func NewServiceWithOptions(apiKey string, timeout time.Duration, baseURL string) *Service {
	return &Service{Client: route4me.NewClientWithOptions(apiKey, timeout, baseURL)}
}

// ReviewParams contains writable review fields. Nil pointers omit fields;
// non-nil pointers retain explicit empty strings and zero ratings. Rating uses
// exact numeric JSON and supports the fractional ratings in the cURL/.NET
// contracts. Review identifiers are supplied separately for updates.
type ReviewParams struct {
	TrackingNumber *string      `json:"tracking_number,omitempty"`
	Review         *string      `json:"review,omitempty"`
	Rating         *json.Number `json:"rating,omitempty"`
}

// Review is the published review resource. Ratings retain their numeric text.
type Review struct {
	ID             string       `json:"rating_id"`
	TrackingNumber *string      `json:"tracking_number"`
	Review         *string      `json:"review"`
	Rating         *json.Number `json:"rating"`
	AddedAt        *string      `json:"added_at"`
}

// Response retains the complete JSON response and a private copy of its headers.
// Body can include fields not represented by the typed result.
type Response struct {
	Body       json.RawMessage
	StatusCode int
	Header     http.Header
}

// ReviewResult accepts both the bare cURL/schema resource and the .NET data
// envelope. A null data field remains a nil Review; Body retains that distinction.
type ReviewResult struct {
	Response
	Review *Review
}

// ListOptions selects one page. Nil scalar pointers omit filters; non-nil
// pointers preserve zero/empty values. Ratings and MemberIDs use the schema's
// repeated query keys in caller order. MemberID is the separate singular filter
// in the .NET contract. No defaults or automatic pagination are added.
type ListOptions struct {
	Page           *int64
	PerPage        *int64
	MemberID       *int64
	Ratings        []int64
	MemberIDs      []int64
	Start          *string
	End            *string
	Comments       *string
	Text           *string
	TrackingNumber *string
}

// Pagination preserves the schema's page and the fixture's current_page keys.
// Link values are returned as data and are never followed.
type Pagination struct {
	PerPage     *json.Number `json:"per_page"`
	Page        *json.Number `json:"page"`
	CurrentPage *json.Number `json:"current_page"`
	Path        *string      `json:"path"`
	First       *string      `json:"first"`
	Prev        *string      `json:"prev"`
	Next        *string      `json:"next"`
}

// Total contains a rating-type count without narrowing its numeric precision.
type Total struct {
	Type     *json.Number `json:"type"`
	Quantity *json.Number `json:"quantity"`
}

// Page retains the ordered review data, pagination and totals. Empty arrays
// remain distinct from absent/null arrays.
type Page struct {
	Response   `json:"-"`
	Data       []Review    `json:"data"`
	Pagination *Pagination `json:"simple_pagination"`
	Total      []Total     `json:"total"`
}

// Settings contains the fields demonstrated by the public settings responses.
type Settings struct {
	Question            *string `json:"question"`
	LogoPath            *string `json:"logo_path"`
	LogoBackgroundColor *string `json:"logo_background_color"`
}

// SettingsResult accepts the tracking-number data envelope and the bare
// authenticated-member response. Body preserves all additional settings.
type SettingsResult struct {
	Response
	Settings *Settings
}

// SettingsParams contains the demonstrated JSON settings-upload fields.
// Nil fields are omitted; empty strings are explicit. This is a JSON update,
// not a logo-file upload.
type SettingsParams struct {
	Question            *string `json:"question,omitempty"`
	LogoBackgroundColor *string `json:"logo_background_color,omitempty"`
}

// SettingsUploadResult retains the acknowledgment independently of HTTP status.
// Inspect Status and Messages; successful HTTP delivery does not imply that
// validation or the settings update succeeded.
type SettingsUploadResult struct {
	Response `json:"-"`
	Status   *bool               `json:"status"`
	Code     *json.Number        `json:"code"`
	ExitCode *json.Number        `json:"exit_code"`
	Messages map[string][]string `json:"messages"`
}

// Create submits a JSON review to the collection endpoint.
func (s *Service) Create(input *ReviewParams) (*ReviewResult, error) {
	return s.writeReview(http.MethodPost, endpoint, input)
}

// Get retrieves a review by its opaque rating ID.
func (s *Service) Get(id string) (*ReviewResult, error) {
	path, err := reviewPath(id)
	if err != nil {
		return nil, err
	}
	return s.reviewRequest(http.MethodGet, path, nil)
}

// Update uses the documented PUT on the review-ID endpoint. It does not fall
// back to PATCH or submit a second update request.
func (s *Service) Update(id string, input *ReviewParams) (*ReviewResult, error) {
	path, err := reviewPath(id)
	if err != nil {
		return nil, err
	}
	return s.writeReview(http.MethodPut, path, input)
}

// Patch uses the separately documented PATCH on the review-ID endpoint.
func (s *Service) Patch(id string, input *ReviewParams) (*ReviewResult, error) {
	path, err := reviewPath(id)
	if err != nil {
		return nil, err
	}
	return s.writeReview(http.MethodPatch, path, input)
}

func reviewPath(id string) (string, error) {
	if strings.TrimSpace(id) == "" || id == "." || id == ".." {
		return "", errors.New("driverreviews: a review ID is required")
	}
	return endpoint + "/" + url.PathEscape(id), nil
}

func (s *Service) writeReview(method, path string, input *ReviewParams) (*ReviewResult, error) {
	if input == nil {
		return nil, errors.New("driverreviews: review fields are required")
	}
	return s.reviewRequest(method, path, input)
}

func (s *Service) reviewRequest(method, path string, input interface{}) (*ReviewResult, error) {
	response, err := s.request(method, path, nil, input)
	if err != nil {
		return nil, err
	}
	result := &ReviewResult{Response: *response}
	if err := decodeResource(response.Body, &result.Review); err != nil {
		return nil, err
	}
	return result, nil
}

// List retrieves one response with optional filters and no follow-up requests.
func (s *Service) List(options *ListOptions) (*Page, error) {
	query := url.Values{}
	if options != nil {
		for key, value := range map[string]*int64{"page": options.Page, "per_page": options.PerPage, "member_id": options.MemberID} {
			if value != nil {
				query.Set(key, strconv.FormatInt(*value, 10))
			}
		}
		for key, value := range map[string]*string{"start": options.Start, "end": options.End, "comments": options.Comments, "text": options.Text, "tracking_number": options.TrackingNumber} {
			if value != nil {
				query.Set(key, *value)
			}
		}
		for _, value := range options.Ratings {
			query.Add("rating", strconv.FormatInt(value, 10))
		}
		for _, value := range options.MemberIDs {
			query.Add("member_ids", strconv.FormatInt(value, 10))
		}
	}
	response, err := s.request(http.MethodGet, endpoint, query, nil)
	if err != nil {
		return nil, err
	}
	result := &Page{}
	if err := json.Unmarshal(response.Body, result); err != nil {
		return nil, &requestError{err}
	}
	result.Response = *response
	return result, nil
}

// GetSettings retrieves the settings for a tracking number. The value is sent
// exactly, including an explicit empty string, for server-side validation.
func (s *Service) GetSettings(trackingNumber string) (*SettingsResult, error) {
	return s.settingsRequest(endpoint+"/settings/get", url.Values{"tracking_number": {trackingNumber}})
}

// GetSettingsByMember retrieves settings for the authenticated member. The
// published operation has no member-ID argument or filter.
func (s *Service) GetSettingsByMember() (*SettingsResult, error) {
	return s.settingsRequest(endpoint+"/settings/get-by-member", nil)
}

func (s *Service) settingsRequest(path string, query url.Values) (*SettingsResult, error) {
	response, err := s.request(http.MethodGet, path, query, nil)
	if err != nil {
		return nil, err
	}
	result := &SettingsResult{Response: *response}
	if err := decodeResource(response.Body, &result.Settings); err != nil {
		return nil, err
	}
	return result, nil
}

// UploadSettings submits the demonstrated JSON question and background-color
// fields. A non-nil empty request sends {}; the SDK does not infer defaults.
func (s *Service) UploadSettings(input *SettingsParams) (*SettingsUploadResult, error) {
	if input == nil {
		return nil, errors.New("driverreviews: settings fields are required")
	}
	response, err := s.request(http.MethodPost, endpoint+"/settings/upload", nil, input)
	if err != nil {
		return nil, err
	}
	result := &SettingsUploadResult{}
	if err := json.Unmarshal(response.Body, result); err != nil {
		return nil, &requestError{err}
	}
	result.Response = *response
	return result, nil
}

func decodeResource(body []byte, result interface{}) error {
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return &requestError{err}
	}
	if envelope.Data != nil {
		body = envelope.Data
	}
	if err := json.Unmarshal(body, result); err != nil {
		return &requestError{err}
	}
	return nil
}

// HTTPError retains a non-2xx response without including response or credential
// values in its ordinary error text.
type HTTPError struct {
	Response
}

func (err *HTTPError) Error() string {
	return fmt.Sprintf("driverreviews: HTTP status %d", err.StatusCode)
}
func (err *HTTPError) Unwrap() error { return route4me.InvalidStatusCode }

type requestError struct{ cause error }

func (err *requestError) Error() string { return "driverreviews: request failed" }
func (err *requestError) Unwrap() error { return err.cause }
func (err *requestError) Timeout() bool {
	var timeout interface{ Timeout() bool }
	return errors.As(err.cause, &timeout) && timeout.Timeout()
}

func (s *Service) request(method, path string, query url.Values, input interface{}) (*Response, error) {
	if query == nil {
		query = url.Values{}
	}
	query.Set("api_key", s.Client.APIKey)
	var body io.Reader
	var size int
	if input != nil {
		encoded, err := json.Marshal(input)
		if err != nil {
			return nil, &requestError{err}
		}
		body, size = io.NopCloser(bytes.NewReader(encoded)), len(encoded)
	}
	request, err := http.NewRequest(method, s.Client.BaseURL+path, body)
	if err != nil {
		return nil, &requestError{err}
	}
	request.URL.RawQuery = query.Encode()
	request.Header.Set("Accept", "application/json")
	if input != nil {
		request.Header.Set("Content-Type", "application/json")
		request.ContentLength = int64(size)
	}
	client := *s.Client.Client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(request)
	if err != nil {
		return nil, &requestError{err}
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, &requestError{err}
	}
	result := &Response{Body: data, StatusCode: response.StatusCode, Header: response.Header.Clone()}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, &HTTPError{Response: *result}
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, errors.New("driverreviews: expected a JSON response object")
	}
	return result, nil
}
