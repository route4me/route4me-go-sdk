// Package podworkflows configures proof-of-delivery workflows through the
// published v5 workflows API. It does not execute workflow actions.
package podworkflows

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

// BaseURL is the published workflow host and base path.
const BaseURL = "https://wh.route4me.com/modules"
const endpoint = "/api/v5.0/workflows"

// Service accesses workflow configuration with the configured client.
type Service struct {
	Client *route4me.Client
}

// NewService selects the published host and default timeout without requests.
func NewService(apiKey string) *Service {
	return NewServiceWithOptions(apiKey, route4me.DefaultTimeout, BaseURL)
}

// NewServiceWithOptions selects a custom base URL and timeout without requests.
func NewServiceWithOptions(apiKey string, timeout time.Duration, baseURL string) *Service {
	return &Service{Client: route4me.NewClientWithOptions(apiKey, timeout, baseURL)}
}

// Object preserves workflow fields, exact numeric values and polymorphic action
// definitions. Published fields include workflow_guid, workflow_id,
// root_member_id, is_enabled, is_default, title, done_actions and failed_actions.
type Object map[string]json.RawMessage

// Response retains a workflow data envelope and all its original metadata.
// Missing/null data remains nil; an empty data object remains nonnil.
type Response struct {
	Data Object          `json:"data"`
	Raw  json.RawMessage `json:"-"`
}

// Page retains one list response in server order. TotalItemsCount is raw JSON
// to preserve numeric precision and absent/null distinctions. Raw retains all
// envelope fields. A returned cursor is not followed automatically.
type Page struct {
	Data            []Object        `json:"data"`
	NextPageCursor  *string         `json:"next_page_cursor"`
	TotalItemsCount json.RawMessage `json:"total_items_count"`
	Raw             json.RawMessage `json:"-"`
}

// ListOptions controls a single list request. Nil pointers omit their query
// fields; explicit zero/empty values are retained. OrderBy contains ordered
// field/direction pairs, encoded as order_by[i][0] and order_by[i][1].
type ListOptions struct {
	PerPage     *int64
	Cursor      *string
	SearchQuery *string
	OrderBy     [][2]string
}

// List retrieves one page without changing the options or following its cursor.
func (s *Service) List(options *ListOptions) (*Page, error) {
	query := url.Values{}
	if options != nil {
		if options.PerPage != nil {
			query.Set("per_page", strconv.FormatInt(*options.PerPage, 10))
		}
		if options.Cursor != nil {
			query.Set("cursor", *options.Cursor)
		}
		if options.SearchQuery != nil {
			query.Set("search_query", *options.SearchQuery)
		}
		for i, pair := range options.OrderBy {
			prefix := "order_by[" + strconv.Itoa(i) + "]"
			query.Set(prefix+"[0]", pair[0])
			query.Set(prefix+"[1]", pair[1])
		}
	}
	body, err := s.request(http.MethodGet, endpoint, query, nil)
	if err != nil {
		return nil, err
	}
	var result *Page
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errors.New("podworkflows: expected a page envelope")
	}
	result.Raw = body
	return result, nil
}

// Get retrieves an opaque workflow GUID, escaped as one path segment.
func (s *Service) Get(guid string) (*Response, error) {
	path, err := workflowPath(guid)
	if err != nil {
		return nil, err
	}
	return s.workflow(http.MethodGet, path, nil)
}

// Create sends a JSON object without changing fields or action definitions.
// The API validates workflow semantics; only the object shape is checked here.
func (s *Service) Create(workflow json.RawMessage) (*Response, error) {
	if !isObject(workflow) {
		return nil, errors.New("podworkflows: a workflow object is required")
	}
	return s.workflow(http.MethodPost, endpoint, workflow)
}

// Update sends the supplied object unchanged to the GUID-specific PUT path.
// Omitted, empty, null, false and zero fields remain distinct.
func (s *Service) Update(guid string, workflow json.RawMessage) (*Response, error) {
	path, err := workflowPath(guid)
	if err != nil {
		return nil, err
	}
	if !isObject(workflow) {
		return nil, errors.New("podworkflows: a workflow object is required")
	}
	return s.workflow(http.MethodPut, path, workflow)
}

func (s *Service) workflow(method, path string, payload json.RawMessage) (*Response, error) {
	body, err := s.request(method, path, nil, payload)
	if err != nil {
		return nil, err
	}
	var result *Response
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errors.New("podworkflows: expected a workflow envelope")
	}
	result.Raw = body
	return result, nil
}

// Deletion retains the published status acknowledgment and its full JSON body.
// Status distinguishes missing/null from false. HTTP success alone does not
// establish application success; additional response fields remain in Raw.
type Deletion struct {
	Status *bool           `json:"status"`
	Raw    json.RawMessage `json:"-"`
}

// Delete submits the GUID-specific DELETE with no body or implicit follow-up.
func (s *Service) Delete(guid string) (*Deletion, error) {
	path, err := workflowPath(guid)
	if err != nil {
		return nil, err
	}
	body, err := s.request(http.MethodDelete, path, nil, nil)
	if err != nil {
		return nil, err
	}
	var result *Deletion
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errors.New("podworkflows: expected a deletion acknowledgment")
	}
	result.Raw = body
	return result, nil
}

func workflowPath(guid string) (string, error) {
	if strings.TrimSpace(guid) == "" || guid == "." || guid == ".." {
		return "", errors.New("podworkflows: a workflow GUID path segment is required")
	}
	return endpoint + "/" + url.PathEscape(guid), nil
}

func isObject(body []byte) bool {
	trimmed := bytes.TrimSpace(body)
	return json.Valid(body) && len(trimmed) > 0 && trimmed[0] == '{'
}

// HTTPError retains an unexpected status and response without rendering them.
type HTTPError struct {
	StatusCode int
	Body       []byte
}

func (err *HTTPError) Error() string {
	return fmt.Sprintf("podworkflows: HTTP status %d", err.StatusCode)
}
func (err *HTTPError) Unwrap() error { return route4me.InvalidStatusCode }

type requestError struct{ cause error }

func (err *requestError) Error() string { return "podworkflows: request failed" }
func (err *requestError) Unwrap() error { return err.cause }
func (err *requestError) Timeout() bool {
	var timeout interface{ Timeout() bool }
	return errors.As(err.cause, &timeout) && timeout.Timeout()
}

func (s *Service) request(method, path string, query url.Values, payload json.RawMessage) ([]byte, error) {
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
	if len(query) != 0 {
		request.URL.RawQuery += "&" + query.Encode()
	}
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
