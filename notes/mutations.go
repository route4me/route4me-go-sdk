package notes

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

// CreateParams contains the documented JSON note creation fields. RouteID and
// Contents must be nonblank. Optional pointers retain explicit zero and empty
// values. File is an opaque API string: the SDK does not open a local file or
// fetch a URL. UploadType follows the published route-note cURL payload.
// A nil CustomNoteTypes pointer omits the field; a pointer to [] sends [].
// A pointer to a nil slice is rejected rather than inventing a null operation.
type CreateParams struct {
	RouteID         string   `json:"route_id"`
	Contents        string   `json:"strNoteContents"`
	AddressID       *int64   `json:"address_id,omitempty"`
	DestinationUUID *string  `json:"destination_uuid,omitempty"`
	UpdateType      *string  `json:"strUpdateType,omitempty"`
	Latitude        *float64 `json:"dev_lat,omitempty"`
	Longitude       *float64 `json:"dev_lng,omitempty"`
	Speed           *float64 `json:"remote_speed,omitempty"`
	Altitude        *float64 `json:"remote_altitude,omitempty"`
	File            *string  `json:"file,omitempty"`
	UploadType      *string  `json:"upload_type,omitempty"`
	DeviceType      *string  `json:"device_type,omitempty"`
	CustomNoteTypes *[]int64 `json:"custom_note_type,omitempty"`
	UTCTime         *int64   `json:"utc_time,omitempty"`
}

// UpdateParams contains only the documented mutable note fields. Nil fields
// are omitted, and non-nil pointers retain explicit empty strings/arrays.
// An explicit empty object is permitted by the reference update contract.
// File remains an opaque API string; CustomNoteTypes follows CreateParams.
type UpdateParams struct {
	Contents        *string  `json:"strNoteContents,omitempty"`
	UpdateType      *string  `json:"strUpdateType,omitempty"`
	File            *string  `json:"file,omitempty"`
	DeviceType      *string  `json:"device_type,omitempty"`
	CustomNoteTypes *[]int64 `json:"custom_note_type,omitempty"`
}

// DeleteResult retains the deletion acknowledgment, including explicit false,
// exact optional note ID and unknown response properties. HTTP success is not
// interpreted as a true status. Raw may contain account data.
type DeleteResult struct {
	Status *bool           `json:"status"`
	NoteID *json.Number    `json:"note_id"`
	Raw    json.RawMessage `json:"-"`
}

// Create posts one JSON note to /notes and returns the bare note resource.
// This also implements the published Add notes to route cURL operation.
func (s *Service) Create(input *CreateParams) (*NoteResult, error) {
	if input == nil || strings.TrimSpace(input.RouteID) == "" || strings.TrimSpace(input.Contents) == "" {
		return nil, errors.New("notes: a route ID and note contents are required")
	}
	if input.CustomNoteTypes != nil && *input.CustomNoteTypes == nil {
		return nil, errors.New("notes: custom note types must be an array")
	}
	return s.writeNote(endpoint, input)
}

// Update posts the supplied changes to /notes/{note_id}. The escaped path ID
// is separate from the writable body, and no route association is reassigned.
func (s *Service) Update(id string, input *UpdateParams) (*NoteResult, error) {
	path, err := idPath(endpoint+"/", id)
	if err != nil {
		return nil, err
	}
	if input == nil {
		return nil, errors.New("notes: update parameters are required")
	}
	if input.CustomNoteTypes != nil && *input.CustomNoteTypes == nil {
		return nil, errors.New("notes: custom note types must be an array")
	}
	return s.writeNote(path, input)
}

// Delete sends a bodyless DELETE to /notes/{note_id}. It retains the server's
// acknowledgment without polling, retries or redirect handling on another path.
func (s *Service) Delete(id string) (*DeleteResult, error) {
	path, err := idPath(endpoint+"/", id)
	if err != nil {
		return nil, err
	}
	var result *DeleteResult
	body, err := s.request(http.MethodDelete, path, nil, nil, &result)
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errors.New("notes: expected a delete acknowledgment object")
	}
	result.Raw = body
	return result, nil
}

func (s *Service) writeNote(path string, input interface{}) (*NoteResult, error) {
	payload, err := json.Marshal(input)
	if err != nil {
		return nil, &requestError{cause: err}
	}
	var result *NoteResult
	body, err := s.request(http.MethodPost, path, nil, payload, &result)
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errors.New("notes: expected a note object")
	}
	result.Raw = body
	return result, nil
}
