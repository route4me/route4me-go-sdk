// Package optimizationprofiles provides the published v5 optimization-profile
// reads, update, deletion and entity actions. It does not run an optimization.
package optimizationprofiles

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

// BaseURL is the published host and base path for v5 optimization profiles.
const BaseURL = "https://wh.route4me.com/modules"
const endpoint = "/api/v5.0/optimization-profiles"

// Service accesses optimization profiles using the configured client.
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

// Object preserves field names, value types and exact JSON numbers. Profile
// settings and nested entity data/config objects are not flattened or converted.
type Object map[string]json.RawMessage

// Collection retains an items envelope in server order. List returns profiles;
// entity actions return entity records. Raw retains all envelope fields.
type Collection struct {
	Items []Object        `json:"items"`
	Raw   json.RawMessage `json:"-"`
}

// ProfileResponse retains the data envelope of a profile get/update. Missing
// and null data remain nil. Raw preserves metadata and unknown envelope fields.
type ProfileResponse struct {
	Data Object          `json:"data"`
	Raw  json.RawMessage `json:"-"`
}

// Deletion retains a deletion acknowledgment. Status distinguishes absent/null
// from false. HTTP success does not independently establish application success.
type Deletion struct {
	Status *bool           `json:"status"`
	Raw    json.RawMessage `json:"-"`
}

// List reads GET /optimization-profiles/data-list. It makes no page follow-ups.
func (s *Service) List() (*Collection, error) {
	return s.collection(http.MethodGet, endpoint+"/data-list", nil)
}

// Get retrieves one opaque profile ID, escaped as a single path segment.
func (s *Service) Get(id string) (*ProfileResponse, error) {
	return s.profile(http.MethodGet, id, nil)
}

// Create posts a profile with a nonblank profile_name. Optional routing
// settings, explicit nulls and the original numeric text are sent unchanged.
// The API returns the created profile in a data envelope.
func (s *Service) Create(fields json.RawMessage) (*ProfileResponse, error) {
	var object Object
	if err := json.Unmarshal(fields, &object); err != nil {
		return nil, err
	}
	var name string
	if err := json.Unmarshal(object["profile_name"], &name); err != nil || strings.TrimSpace(name) == "" {
		return nil, errors.New("optimizationprofiles: a nonblank profile_name is required")
	}
	return s.requestProfile(http.MethodPost, endpoint, fields)
}

// Update sends the supplied JSON object unchanged to the ID-specific PUT path.
// Profile fields include profile_name, is_default and optional routing settings.
// No defaults are inserted: absent, false, zero, empty and null stay distinct.
// The API validates field semantics; this method validates only an object body.
func (s *Service) Update(id string, fields json.RawMessage) (*ProfileResponse, error) {
	if !isObject(fields) {
		return nil, errors.New("optimizationprofiles: an update object is required")
	}
	return s.profile(http.MethodPut, id, fields)
}

// SaveEntities posts an object containing a nonempty items array to
// /save-entities. Published items have optional guid, id and parts; parts have
// guid and object-valued data/config fields. These fields remain caller supplied.
// Nested values and array order are retained without generated IDs or defaults.
func (s *Service) SaveEntities(request json.RawMessage) (*Collection, error) {
	return s.entities("/save-entities", request)
}

// DeleteEntities posts an object containing a nonempty items array to
// /delete-entities. The published item contains a string id. This is distinct
// from deleting a profile; no profile DELETE or follow-up request is performed.
func (s *Service) DeleteEntities(request json.RawMessage) (*Collection, error) {
	return s.entities("/delete-entities", request)
}

func (s *Service) entities(action string, request json.RawMessage) (*Collection, error) {
	if !isObject(request) {
		return nil, errors.New("optimizationprofiles: an entity request object is required")
	}
	var input struct {
		Items []json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(request, &input); err != nil {
		return nil, err
	}
	if len(input.Items) == 0 {
		return nil, errors.New("optimizationprofiles: at least one entity item is required")
	}
	return s.collection(http.MethodPost, endpoint+action, request)
}

func (s *Service) collection(method, path string, payload json.RawMessage) (*Collection, error) {
	body, err := s.request(method, path, payload)
	if err != nil {
		return nil, err
	}
	var result *Collection
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errors.New("optimizationprofiles: expected an items envelope")
	}
	result.Raw = body
	return result, nil
}

func (s *Service) profile(method, id string, payload json.RawMessage) (*ProfileResponse, error) {
	path, err := profilePath(id)
	if err != nil {
		return nil, err
	}
	return s.requestProfile(method, path, payload)
}

func (s *Service) requestProfile(method, path string, payload json.RawMessage) (*ProfileResponse, error) {
	body, err := s.request(method, path, payload)
	if err != nil {
		return nil, err
	}
	var result *ProfileResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errors.New("optimizationprofiles: expected a profile envelope")
	}
	result.Raw = body
	return result, nil
}

// Delete submits the ID-specific DELETE with no body and returns its status
// acknowledgment, without retries, fallback paths or confirmation requests.
func (s *Service) Delete(id string) (*Deletion, error) {
	path, err := profilePath(id)
	if err != nil {
		return nil, err
	}
	body, err := s.request(http.MethodDelete, path, nil)
	if err != nil {
		return nil, err
	}
	var result *Deletion
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errors.New("optimizationprofiles: expected a deletion acknowledgment")
	}
	result.Raw = body
	return result, nil
}

func profilePath(id string) (string, error) {
	if strings.TrimSpace(id) == "" || id == "." || id == ".." {
		return "", errors.New("optimizationprofiles: a profile ID path segment is required")
	}
	return endpoint + "/" + url.PathEscape(id), nil
}

func isObject(body []byte) bool {
	trimmed := bytes.TrimSpace(body)
	return json.Valid(body) && len(trimmed) > 0 && trimmed[0] == '{'
}

// HTTPError retains an unexpected status and body without logging their content.
type HTTPError struct {
	StatusCode int
	Body       []byte
}

func (err *HTTPError) Error() string {
	return fmt.Sprintf("optimizationprofiles: HTTP status %d", err.StatusCode)
}
func (err *HTTPError) Unwrap() error { return route4me.InvalidStatusCode }

type requestError struct{ cause error }

func (err *requestError) Error() string { return "optimizationprofiles: request failed" }
func (err *requestError) Unwrap() error { return err.cause }
func (err *requestError) Timeout() bool {
	var timeout interface{ Timeout() bool }
	return errors.As(err.cause, &timeout) && timeout.Timeout()
}

// Use the published api_key-only query. Copy payload ownership and the HTTP
// client; retain its transport/timeout while refusing redirects. No SDK retry,
// authentication exchange or implicit follow-up is added.
func (s *Service) request(method, path string, payload json.RawMessage) ([]byte, error) {
	var reader io.Reader
	if payload != nil {
		reader = bytes.NewReader(append([]byte(nil), payload...))
	}
	request, err := http.NewRequest(method, s.Client.BaseURL+path, reader)
	if err != nil {
		return nil, &requestError{cause: err}
	}
	request.GetBody = nil
	request.URL.RawQuery = "api_key=" + url.QueryEscape(s.Client.APIKey)
	request.Header.Set("Accept", "application/json")
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	client := *s.Client.Client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(request)
	if err != nil {
		return nil, &requestError{cause: err}
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, &requestError{cause: err}
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, &HTTPError{StatusCode: response.StatusCode, Body: body}
	}
	return body, nil
}
