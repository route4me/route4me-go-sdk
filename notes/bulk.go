package notes

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

// CustomTypeParams defines a /notes/custom-types creation request. Name must
// be nonblank and Values must contain at least one entry. FieldType may be
// omitted or set to 1 through 4, as required by the reference SDK.
type CustomTypeParams struct {
	Name      string   `json:"note_custom_type"`
	Values    []string `json:"note_custom_type_values"`
	FieldType *int     `json:"note_custom_field_type,omitempty"`
}

// BulkNote contains the published bulk note fields. RouteID and Contents are
// required; optional pointers preserve explicit zero and empty values. File
// and UploadID are opaque strings, never read or fetched by the SDK.
// CustomNoteTypes follows CreateParams: nil omits it, a pointer to [] sends [],
// and a pointer to a nil slice is rejected.
type BulkNote struct {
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
	DeviceType      *string  `json:"device_type,omitempty"`
	CustomNoteTypes *[]int64 `json:"custom_note_type,omitempty"`
	UTCTime         *int64   `json:"utc_time,omitempty"`
	UploadID        *string  `json:"upload_id,omitempty"`
}

// BulkCreateParams sends a nonempty, ordered notes array and an optional
// request-level device type. Per-note device types are forwarded independently.
type BulkCreateParams struct {
	Notes      []BulkNote `json:"notes"`
	DeviceType *string    `json:"device_type,omitempty"`
}

// BulkResult retains the status/async acknowledgment and complete response.
// Neither flag is inferred from HTTP success; nil, false and true are distinct.
// Raw preserves unknown properties. The SDK does not poll for completion.
type BulkResult struct {
	Status *bool           `json:"status"`
	Async  *bool           `json:"async"`
	Raw    json.RawMessage `json:"-"`
}

// CreateCustomType sends one JSON POST to /notes/custom-types and returns the
// collection envelope. This is separate from routing.V5Service's
// /custom-note-type API and the legacy /api.v4/note_custom_types.php endpoint.
func (s *Service) CreateCustomType(input *CustomTypeParams) (*CustomTypesResult, error) {
	if input == nil || strings.TrimSpace(input.Name) == "" || len(input.Values) == 0 {
		return nil, errors.New("notes: a custom type name and values are required")
	}
	if input.FieldType != nil && (*input.FieldType < 1 || *input.FieldType > 4) {
		return nil, errors.New("notes: custom field type must be between 1 and 4")
	}
	payload, err := json.Marshal(input)
	if err != nil {
		return nil, &requestError{cause: err}
	}
	var result *CustomTypesResult
	body, err := s.request(http.MethodPost, endpoint+"/custom-types", nil, payload, &result)
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errors.New("notes: expected a custom-types object")
	}
	result.Raw = body
	return result, nil
}

// BulkCreate sends one JSON POST to /notes/bulk-create, the path used by the
// published .NET and cURL operations. It preserves input order and does not
// split requests, retry failed writes, follow redirects or poll async results.
func (s *Service) BulkCreate(input *BulkCreateParams) (*BulkResult, error) {
	if input == nil || len(input.Notes) == 0 {
		return nil, errors.New("notes: at least one bulk note is required")
	}
	for i := range input.Notes {
		note := &input.Notes[i]
		if strings.TrimSpace(note.RouteID) == "" || strings.TrimSpace(note.Contents) == "" {
			return nil, errors.New("notes: each bulk note requires a route ID and contents")
		}
		if note.CustomNoteTypes != nil && *note.CustomNoteTypes == nil {
			return nil, errors.New("notes: custom note types must be an array")
		}
	}
	payload, err := json.Marshal(input)
	if err != nil {
		return nil, &requestError{cause: err}
	}
	var result *BulkResult
	body, err := s.request(http.MethodPost, endpoint+"/bulk-create", nil, payload, &result)
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errors.New("notes: expected a bulk acknowledgment object")
	}
	result.Raw = body
	return result, nil
}
