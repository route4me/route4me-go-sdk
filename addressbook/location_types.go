package addressbook

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
)

const locationTypesEndpoint = "/api/v5.0/address-book/locations/types"

// LocationTypeFields retains a location-type object without coercing field types
// or discarding unknown fields. Published fields include location_type_id, name
// and description (strings), is_parent_type and is_child_type (nullable booleans),
// and root_member_id (a nullable integer). Raw values preserve numeric precision.
type LocationTypeFields map[string]json.RawMessage

// LocationTypePage retains one collection response in server order. Meta and
// Links are not interpreted or followed. Raw retains the entire response.
type LocationTypePage struct {
	Data  []LocationTypeFields `json:"data"`
	Meta  json.RawMessage      `json:"meta"`
	Links json.RawMessage      `json:"links"`
	Raw   json.RawMessage      `json:"-"`
}

// LocationTypeUpdate supplies the published PUT body. Name must not be blank.
// Nil Description omits the field; a pointer to "" sends an empty string.
// Both boolean flags are always sent, including false, as in the reference SDK.
type LocationTypeUpdate struct {
	Name         string  `json:"name"`
	Description  *string `json:"description,omitempty"`
	IsParentType bool    `json:"is_parent_type"`
	IsChildType  bool    `json:"is_child_type"`
}

// LocationTypeCreate supplies the name, optional description and both
// parent/child flags in a new location-type request.
type LocationTypeCreate LocationTypeUpdate

// CreateLocationType posts a location type to the collection and returns the
// created object. The name must contain a non-whitespace character.
func (s *V5Service) CreateLocationType(input *LocationTypeCreate) (LocationTypeFields, error) {
	if input == nil || strings.TrimSpace(input.Name) == "" {
		return nil, errors.New("addressbook: a location-type name is required")
	}
	return s.requestLocationTypeFields(http.MethodPost, locationTypesEndpoint, input)
}

// LocationTypeDeletion retains the deletion acknowledgment. Status preserves
// absent/null versus false; callers must inspect it rather than infer deletion
// from HTTP success. Raw retains any additional acknowledgment fields.
type LocationTypeDeletion struct {
	Status *bool           `json:"status"`
	Raw    json.RawMessage `json:"-"`
}

// GetLocationTypes reads the unfiltered collection. It makes one request without
// inferring pagination or sending filters that the reference wrapper discards.
func (s *V5Service) GetLocationTypes() (*LocationTypePage, error) {
	body, err := s.locationTypeRequest(http.MethodGet, locationTypesEndpoint, nil)
	if err != nil {
		return nil, err
	}
	var result *LocationTypePage
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errors.New("addressbook: expected a location-type collection object")
	}
	result.Raw = body
	return result, nil
}

// GetLocationType reads one opaque string ID, escaped as a single path segment.
func (s *V5Service) GetLocationType(id string) (LocationTypeFields, error) {
	return s.locationTypeByID(http.MethodGet, id, nil)
}

// UpdateLocationType sends one PUT to the ID-specific endpoint. It does not
// probe alternate paths, retry, follow redirects or modify the supplied fields.
func (s *V5Service) UpdateLocationType(id string, input *LocationTypeUpdate) (LocationTypeFields, error) {
	if input == nil || strings.TrimSpace(input.Name) == "" {
		return nil, errors.New("addressbook: a location-type name is required")
	}
	return s.locationTypeByID(http.MethodPut, id, input)
}

func locationTypePath(id string) (string, error) {
	if strings.TrimSpace(id) == "" || id == "." || id == ".." {
		return "", errors.New("addressbook: a location-type ID path segment is required")
	}
	return locationTypesEndpoint + "/" + url.PathEscape(id), nil
}

func (s *V5Service) locationTypeByID(method, id string, input interface{}) (LocationTypeFields, error) {
	path, err := locationTypePath(id)
	if err != nil {
		return nil, err
	}
	return s.requestLocationTypeFields(method, path, input)
}

func (s *V5Service) requestLocationTypeFields(method, path string, input interface{}) (LocationTypeFields, error) {
	body, err := s.locationTypeRequest(method, path, input)
	if err != nil {
		return nil, err
	}
	var result LocationTypeFields
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errors.New("addressbook: expected a location-type object")
	}
	return result, nil
}

// DeleteLocationType uses DELETE on the ID-specific endpoint with no body.
// It returns the acknowledgment without read-back, polling or a fallback call.
func (s *V5Service) DeleteLocationType(id string) (*LocationTypeDeletion, error) {
	path, err := locationTypePath(id)
	if err != nil {
		return nil, err
	}
	body, err := s.locationTypeRequest(http.MethodDelete, path, nil)
	if err != nil {
		return nil, err
	}
	var result *LocationTypeDeletion
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errors.New("addressbook: expected a location-type deletion object")
	}
	result.Raw = body
	return result, nil
}

type locationTypeRequestError struct{ cause error }

func (err *locationTypeRequestError) Error() string {
	return "addressbook: location-type request failed"
}
func (err *locationTypeRequestError) Unwrap() error { return err.cause }
func (err *locationTypeRequestError) Timeout() bool {
	var timeout interface{ Timeout() bool }
	return errors.As(err.cause, &timeout) && timeout.Timeout()
}

// The published cURL requests use api_key only. The configured host, transport
// and timeout are retained, with redirects refused on a private HTTP client copy.
// A complete 2xx response is decoded by the caller; read errors take precedence.
func (s *V5Service) locationTypeRequest(method, path string, input interface{}) ([]byte, error) {
	var reader io.Reader
	if input != nil {
		body, err := json.Marshal(input)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(body)
	}
	request, err := http.NewRequest(method, s.Client.BaseURL+path, reader)
	if err != nil {
		return nil, &locationTypeRequestError{cause: err}
	}
	request.URL.RawQuery = "api_key=" + url.QueryEscape(s.Client.APIKey)
	request.Header.Set("Accept", "application/json")
	if input != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	client := *s.Client.Client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(request)
	if err != nil {
		return nil, &locationTypeRequestError{cause: err}
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, &locationTypeRequestError{cause: err}
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, &HTTPError{StatusCode: response.StatusCode, Body: body}
	}
	return body, nil
}
