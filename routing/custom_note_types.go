package routing

import (
	"encoding/json"
	"errors"
	"net/http"
)

const customNoteTypeEndpoint = "/api/v5.0/custom-note-type"

// CustomNoteType lists the values that may be recorded under a named note type.
type CustomNoteType struct {
	ID            json.Number `json:"note_custom_type_id"`
	Name          string      `json:"note_custom_type"`
	OwnerMemberID json.Number `json:"root_owner_member_id"`
	Values        []string    `json:"note_custom_type_values"`
}

// GetCustomNoteTypes reads the note types in server order.
func (s *V5Service) GetCustomNoteTypes() ([]CustomNoteType, error) {
	body, err := s.v5JSONRequest(http.MethodGet, customNoteTypeEndpoint, nil, nil)
	if err != nil {
		return nil, err
	}
	var result []CustomNoteType
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}
	return result, nil
}

// CreateCustomNoteType submits one named note type with its allowed values.
// Nil values omit the field; an empty non-nil slice sends an empty array.
// The JSON reply is retained because the public schema describes result and
// affected while the published example returns type and values.
func (s *V5Service) CreateCustomNoteType(name string, values []string) (json.RawMessage, error) {
	if name == "" {
		return nil, errors.New("routing: a custom note type name is required")
	}
	request := struct {
		Type   string    `json:"type"`
		Values *[]string `json:"values,omitempty"`
	}{Type: name}
	if values != nil {
		request.Values = &values
	}
	payload, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}
	body, err := s.v5JSONRequest(http.MethodPost, customNoteTypeEndpoint, nil, payload)
	if err != nil {
		return nil, err
	}
	if !isJSONObject(body) {
		return nil, errors.New("routing: expected a custom note type acknowledgment object")
	}
	return body, nil
}
