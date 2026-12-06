package notes

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

// LegacyBaseURL is the published host for the v4 custom-note-type API.
const LegacyBaseURL = "https://api.route4me.com"
const legacyTypesEndpoint = "/api.v4/note_custom_types.php"

// LegacyService manages legacy custom note types separately from both v5 APIs.
// Constructing it performs no request. Its client remains caller-configurable.
// All three operations require HTTP 200 and refuse redirects.
type LegacyService struct{ Client *route4me.Client }

// NewLegacyService selects the published API host and default timeout.
func NewLegacyService(apiKey string) *LegacyService {
	return NewLegacyServiceWithOptions(apiKey, route4me.DefaultTimeout, LegacyBaseURL)
}

// NewLegacyServiceWithOptions selects a custom base URL and timeout.
func NewLegacyServiceWithOptions(apiKey string, timeout time.Duration, baseURL string) *LegacyService {
	return &LegacyService{Client: route4me.NewClientWithOptions(apiKey, timeout, baseURL)}
}

// LegacyCustomType retains the four published definition fields. Optional
// numbers preserve exact text, including quoted IDs; Values retains array order.
type LegacyCustomType struct {
	ID            *json.Number `json:"note_custom_type_id"`
	Name          *string      `json:"note_custom_type"`
	OwnerMemberID *json.Number `json:"root_owner_member_id"`
	Values        []string     `json:"note_custom_type_values"`
}

// LegacyCustomTypesResult contains the bare response array and its original JSON.
// Empty and null arrays remain distinct. Raw retains unknown definition fields.
type LegacyCustomTypesResult struct {
	Data []LegacyCustomType `json:"data"`
	Raw  json.RawMessage    `json:"-"`
}

// LegacyCustomTypeResult retains a create/delete acknowledgment. Result is the
// server's literal string, not an inferred success flag. Affected retains exact
// optional numeric text and Raw preserves the complete response object.
type LegacyCustomTypeResult struct {
	Result   *string         `json:"result"`
	Affected *json.Number    `json:"affected"`
	Raw      json.RawMessage `json:"-"`
}

// GetCustomTypes sends a bodyless GET to /api.v4/note_custom_types.php. Only the
// api_key query parameter is added. It returns one bare array without paging.
func (s *LegacyService) GetCustomTypes() (*LegacyCustomTypesResult, error) {
	var data []LegacyCustomType
	raw, err := (&Service{Client: s.Client}).requestWithStatus(http.MethodGet, legacyTypesEndpoint, nil, nil, &data, http.StatusOK)
	if err != nil {
		return nil, err
	}
	return &LegacyCustomTypesResult{Data: data, Raw: raw}, nil
}

// CreateCustomType posts the published type/values JSON object. Name is sent
// unchanged, including an empty string. Nil values omit the field, matching the
// reference SDK; a non-nil empty slice sends []. Values retain order/duplicates.
// The method makes one request and does not infer success from Result.
func (s *LegacyService) CreateCustomType(name string, values []string) (*LegacyCustomTypeResult, error) {
	input := struct {
		Name   string    `json:"type"`
		Values *[]string `json:"values,omitempty"`
	}{Name: name}
	if values != nil {
		input.Values = &values
	}
	return s.writeCustomType(http.MethodPost, input)
}

// DeleteCustomType sends a JSON DELETE body containing the positive integer id.
// The ID is never converted through floating point or moved into the query.
// Redirects and automatic replay are disabled, as for creation.
func (s *LegacyService) DeleteCustomType(id int64) (*LegacyCustomTypeResult, error) {
	if id <= 0 {
		return nil, errors.New("notes: a positive legacy custom type ID is required")
	}
	return s.writeCustomType(http.MethodDelete, struct {
		ID int64 `json:"id"`
	}{ID: id})
}

func (s *LegacyService) writeCustomType(method string, input interface{}) (*LegacyCustomTypeResult, error) {
	payload, err := json.Marshal(input)
	if err != nil {
		return nil, &requestError{cause: err}
	}
	var result *LegacyCustomTypeResult
	raw, err := (&Service{Client: s.Client}).requestWithStatus(method, legacyTypesEndpoint, nil, payload, &result, http.StatusOK)
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errors.New("notes: expected a legacy custom type acknowledgment object")
	}
	result.Raw = raw
	return result, nil
}
