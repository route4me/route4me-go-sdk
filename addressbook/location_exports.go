package addressbook

import (
	"encoding/json"
	"errors"
	"net/http"
)

const locationExportEndpoint = "/api/v5.0/address-book/locations/export"

// LocationExportColumnsRequest extends the shared location request with optional
// included/excluded address IDs. Nil pointers omit arrays, pointers to empty
// slices send [], and pointers to nil slices send null. ID order, duplicates and
// exact int64 values are preserved. No selection defaults are inferred.
type LocationExportColumnsRequest struct {
	LocationListRequest
	AddressIDs  *[]int64 `json:"address_ids,omitempty"`
	ExcludedIDs *[]int64 `json:"excluded_ids,omitempty"`
}

// LocationExportRequest supplies the location export JSON body. It is distinct
// from ContactExportRequest and the /addresses/export APIs. Optional pointers
// preserve omitted, empty and null values. Format and Timezone are JSON fields;
// the client does not add format to the query, select a default file type or
// impose an undocumented format/timezone allowlist.
type LocationExportRequest struct {
	LocationListRequest
	Columns     *[]string `json:"columns,omitempty"`
	AddressIDs  *[]int64  `json:"address_ids,omitempty"`
	ExcludedIDs *[]int64  `json:"excluded_ids,omitempty"`
	Filename    *string   `json:"filename,omitempty"`
	Format      *string   `json:"format,omitempty"`
	Timezone    *string   `json:"tz,omitempty"`
}

// LocationExportColumn describes one published export-column resource.
// Pointers preserve absent/null versus empty strings and an explicit false.
type LocationExportColumn struct {
	FieldName  *string `json:"field_name"`
	FieldTitle *string `json:"field_title"`
	Group      *string `json:"group"`
	Scope      *string `json:"scope"`
	Allowed    *bool   `json:"allowed"`
}

// LocationExportColumnsResult retains the server's bare array in Columns, in
// server order. Raw retains the entire response, including unknown row fields.
// An empty array remains non-nil; a JSON null array remains nil.
type LocationExportColumnsResult struct {
	Columns []LocationExportColumn
	Raw     json.RawMessage
}

// LocationExportResult retains the server's JSON acknowledgment. Status is not
// derived from HTTP success: callers must inspect nil, false and true separately.
// Raw preserves additional response fields without treating them as a file or
// a completion signal. The SDK does not poll or fetch a result after submission.
type LocationExportResult struct {
	Status *bool           `json:"status"`
	Raw    json.RawMessage `json:"-"`
}

// GetLocationsExportColumns submits one POST to /locations/export/columns under
// the address-book base. The cited manager alias delegates to this same POST;
// it is not a separate GET operation. Nil input is rejected; {} is explicit.
func (s *V5Service) GetLocationsExportColumns(input *LocationExportColumnsRequest) (*LocationExportColumnsResult, error) {
	if input == nil {
		return nil, errors.New("addressbook: a location export-column request is required")
	}
	body, err := s.locationExportBody(locationExportEndpoint+"/columns", input)
	if err != nil {
		return nil, err
	}
	result := &LocationExportColumnsResult{Raw: body}
	if err := json.Unmarshal(body, &result.Columns); err != nil {
		return nil, &locationExportError{cause: err}
	}
	return result, nil
}

// ExportLocations submits one POST to /locations/export under the address-book
// base and returns its JSON acknowledgment. A nil request is rejected; an empty
// request sends {} without assuming what selection it means to the server.
// No column lookup, redirect, retry, polling or file download is performed.
func (s *V5Service) ExportLocations(input *LocationExportRequest) (*LocationExportResult, error) {
	if input == nil {
		return nil, errors.New("addressbook: a location export request is required")
	}
	body, err := s.locationExportBody(locationExportEndpoint, input)
	if err != nil {
		return nil, err
	}
	var result *LocationExportResult
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, &locationExportError{cause: err}
	}
	if result == nil {
		return nil, errors.New("addressbook: expected a location export acknowledgment object")
	}
	result.Raw = body
	return result, nil
}

type locationExportError struct{ cause error }

func (err *locationExportError) Error() string {
	return "addressbook: location export request failed"
}
func (err *locationExportError) Unwrap() error { return err.cause }
func (err *locationExportError) Timeout() bool {
	var timeout interface{ Timeout() bool }
	return errors.As(err.cause, &timeout) && timeout.Timeout()
}

func (s *V5Service) locationExportBody(path string, input interface{}) ([]byte, error) {
	// These operations share the published location transport contract: JSON
	// body, api_key-only query, caller's host/client/timeout, no redirects and
	// generic 2xx HTTP success followed by the documented JSON decoding.
	body, err := s.locationTypeRequest(http.MethodPost, path, input)
	if err != nil {
		return nil, &locationExportError{cause: err}
	}
	return body, nil
}
