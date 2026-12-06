package notes

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

// BaseURL is the published v5 notes host and base path.
const BaseURL = "https://wh.route4me.com/modules"
const endpoint = "/api/v5.0/notes"

// Service manages v5 notes separately from the legacy routing note methods and
// the /custom-note-type API. Constructing a service performs no request.
type Service struct{ Client *route4me.Client }

// NewService selects the published host and default timeout.
func NewService(apiKey string) *Service {
	return NewServiceWithOptions(apiKey, route4me.DefaultTimeout, BaseURL)
}

// NewServiceWithOptions selects a custom base URL and timeout.
func NewServiceWithOptions(apiKey string, timeout time.Duration, baseURL string) *Service {
	return &Service{Client: route4me.NewClientWithOptions(apiKey, timeout, baseURL)}
}

// PageOptions selects one page. Nil fields omit the corresponding parameter;
// explicit values must be at least one, as in the reference SDK. No default,
// page-size ceiling or automatic pagination is added.
type PageOptions struct{ Page, PerPage *int64 }

// Note retains the published resource fields. Optional numbers preserve exact
// JSON text, including quoted numbers, and optional strings retain empty values.
// URLs and contents are data only: no attachments or referenced URLs are fetched.
type Note struct {
	ID                 *json.Number      `json:"note_id"`
	UUID               *string           `json:"note_uuid"`
	UploadID           *string           `json:"upload_id"`
	RouteID            *string           `json:"route_id"`
	RouteDestinationID *json.Number      `json:"route_destination_id"`
	DestinationUUID    *string           `json:"destination_uuid"`
	AddedAt            *string           `json:"ts_added"`
	ActivityType       *string           `json:"activity_type"`
	UploadExtension    *string           `json:"upload_extension"`
	UploadURL          *string           `json:"upload_url"`
	UploadType         *string           `json:"upload_type"`
	Contents           *string           `json:"contents"`
	Latitude           *json.Number      `json:"lat"`
	Longitude          *json.Number      `json:"lng"`
	DeviceType         *string           `json:"device_type"`
	CustomTypes        []CustomTypeValue `json:"custom_types"`
}

// UnmarshalJSON accepts the string timestamp in the .NET model and the numeric
// timestamp in the published cURL response. AddedAt keeps its existing string
// type; numeric tokens become exact text without float conversion or units.
// Service responses retain the original representation in Raw.
func (note *Note) UnmarshalJSON(data []byte) error {
	type fields Note
	decoded := fields(*note)
	wire := struct {
		*fields
		AddedAt json.RawMessage `json:"ts_added"`
	}{fields: &decoded}
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	timestamp := bytes.TrimSpace(wire.AddedAt)
	if bytes.Equal(timestamp, []byte("null")) {
		decoded.AddedAt = nil
	} else if len(timestamp) != 0 {
		var text string
		if timestamp[0] == '"' {
			if err := json.Unmarshal(timestamp, &text); err != nil {
				return err
			}
		} else if timestamp[0] == '-' || (timestamp[0] >= '0' && timestamp[0] <= '9') {
			// The enclosing object was decoded successfully, so this is a complete
			// JSON number. Keep its original spelling, including sign and exponent.
			text = string(timestamp)
		} else {
			var number json.Number
			if err := json.Unmarshal(timestamp, &number); err != nil {
				return err
			}
			text = number.String()
		}
		decoded.AddedAt = &text
	}
	*note = Note(decoded)
	return nil
}

// CustomTypeValue is one value attached to a note, in server order.
type CustomTypeValue struct {
	EntryID  *string      `json:"note_custom_entry_id"`
	NoteID   *json.Number `json:"note_id"`
	NoteUUID *string      `json:"note_uuid"`
	TypeID   *json.Number `json:"note_custom_type_id"`
	Value    *string      `json:"note_custom_value"`
	Type     *string      `json:"note_custom_type"`
}

// NoteResult contains the bare note resource and its complete response bytes,
// including unknown fields. Raw may contain private note contents.
type NoteResult struct {
	Note
	Raw json.RawMessage `json:"-"`
}

// Page retains the data envelope and pagination metadata without following it.
// Empty and null data arrays remain distinct. Raw retains the entire response,
// including unknown fields inside individual notes and pagination links.
type Page struct {
	Data        []Note          `json:"data"`
	Total       *json.Number    `json:"total"`
	CurrentPage *json.Number    `json:"current_page"`
	LastPage    *json.Number    `json:"last_page"`
	PerPage     *json.Number    `json:"per_page"`
	Raw         json.RawMessage `json:"-"`
}

// CustomType is a definition returned by /notes/custom-types. This resource is
// distinct from routing.CustomNoteType on the separate /custom-note-type path.
type CustomType struct {
	ID            *json.Number `json:"note_custom_type_id"`
	Name          *string      `json:"note_custom_type"`
	OwnerMemberID *json.Number `json:"root_owner_member_id"`
	Values        []string     `json:"note_custom_type_values"`
	FieldType     *json.Number `json:"note_custom_field_type"`
}

// CustomTypesResult retains status/code and ordered definitions. Status is not
// inferred from HTTP success; omitted/null and explicit false remain distinct.
// Raw retains unfamiliar response fields without interpreting them.
type CustomTypesResult struct {
	Status *bool           `json:"status"`
	Code   *json.Number    `json:"code"`
	Data   []CustomType    `json:"data"`
	Raw    json.RawMessage `json:"-"`
}

// Get retrieves one note by its opaque numeric-text or UUID identifier, escaped
// as one path segment. It does not fetch any attachment referenced in the note.
func (s *Service) Get(id string) (*NoteResult, error) {
	path, err := idPath(endpoint+"/", id)
	if err != nil {
		return nil, err
	}
	var result *NoteResult
	body, err := s.read(path, nil, &result)
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errors.New("notes: expected a note object")
	}
	result.Raw = body
	return result, nil
}

// GetByRoute retrieves one collection from /notes/route/{route_id}.
func (s *Service) GetByRoute(routeID string, options *PageOptions) (*Page, error) {
	return s.getPage(endpoint+"/route/", routeID, options)
}

// GetByDestination retrieves one collection from
// /notes/destination/{route_destination_id}. The identifier is not converted to
// a machine-sized number, so its full text is preserved.
func (s *Service) GetByDestination(destinationID string, options *PageOptions) (*Page, error) {
	return s.getPage(endpoint+"/destination/", destinationID, options)
}

// GetCustomTypes reads the /notes/custom-types collection envelope.
func (s *Service) GetCustomTypes() (*CustomTypesResult, error) {
	var result *CustomTypesResult
	body, err := s.read(endpoint+"/custom-types", nil, &result)
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errors.New("notes: expected a custom-types object")
	}
	result.Raw = body
	return result, nil
}

func (s *Service) getPage(prefix, id string, options *PageOptions) (*Page, error) {
	path, err := idPath(prefix, id)
	if err != nil {
		return nil, err
	}
	var query url.Values
	if options != nil {
		if options.Page != nil && *options.Page < 1 || options.PerPage != nil && *options.PerPage < 1 {
			return nil, errors.New("notes: page and per_page must be positive")
		}
		if options.Page != nil || options.PerPage != nil {
			query = url.Values{}
			if options.Page != nil {
				query.Set("page", strconv.FormatInt(*options.Page, 10))
			}
			if options.PerPage != nil {
				query.Set("per_page", strconv.FormatInt(*options.PerPage, 10))
			}
		}
	}
	var result *Page
	body, err := s.read(path, query, &result)
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errors.New("notes: expected a note collection object")
	}
	result.Raw = body
	return result, nil
}

func idPath(prefix, id string) (string, error) {
	if strings.TrimSpace(id) == "" || id == "." || id == ".." {
		return "", errors.New("notes: an ID path segment is required")
	}
	return prefix + url.PathEscape(id), nil
}

// HTTPError retains a failed HTTP response. Its message excludes body contents.
type HTTPError struct {
	StatusCode int
	Body       []byte
}

func (err *HTTPError) Error() string { return "notes: HTTP status " + strconv.Itoa(err.StatusCode) }
func (err *HTTPError) Unwrap() error { return route4me.InvalidStatusCode }

type requestError struct{ cause error }

func (err *requestError) Error() string { return "notes: request failed" }
func (err *requestError) Unwrap() error { return err.cause }
func (err *requestError) Timeout() bool {
	var timeout interface{ Timeout() bool }
	return errors.As(err.cause, &timeout) && timeout.Timeout()
}

func (s *Service) read(path string, query url.Values, result interface{}) (json.RawMessage, error) {
	return s.request(http.MethodGet, path, query, nil, result)
}

func (s *Service) request(method, path string, query url.Values, payload []byte, result interface{}) (json.RawMessage, error) {
	return s.requestWithStatus(method, path, query, payload, result, 0)
}

func (s *Service) requestWithStatus(method, path string, query url.Values, payload []byte, result interface{}, expectedStatus int) (json.RawMessage, error) {
	var reader io.Reader
	if payload != nil {
		reader = bytes.NewReader(payload)
	}
	request, err := http.NewRequest(method, s.Client.BaseURL+path, reader)
	if err != nil {
		return nil, &requestError{cause: err}
	}
	if len(query) == 0 {
		request.URL.RawQuery = "api_key=" + url.QueryEscape(s.Client.APIKey)
	} else {
		query.Set("api_key", s.Client.APIKey)
		request.URL.RawQuery = query.Encode()
	}
	request.Header.Set("Accept", "application/json")
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
		request.GetBody = nil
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
	if expectedStatus != 0 && response.StatusCode != expectedStatus || expectedStatus == 0 && (response.StatusCode < 200 || response.StatusCode >= 300) {
		return nil, &HTTPError{StatusCode: response.StatusCode, Body: body}
	}
	if err := json.Unmarshal(body, result); err != nil {
		return nil, &requestError{cause: err}
	}
	return body, nil
}
