package routing

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
)

// DestinationRecord contains common destination fields. Raw flag values retain
// the string encodings in the SDK model and boolean encodings in the schema.
// The enclosing response's Raw field retains all remaining destination fields.
type DestinationRecord struct {
	ID           *json.Number    `json:"route_destination_id"`
	Name         string          `json:"destination_name"`
	IsVisited    json.RawMessage `json:"is_visited"`
	IsDeparted   json.RawMessage `json:"is_departed"`
	CustomFields json.RawMessage `json:"custom_fields"`
	Notes        json.RawMessage `json:"notes"`
}

// DestinationDetails is one destination resource, including its complete JSON.
type DestinationDetails struct {
	DestinationRecord
	Raw json.RawMessage `json:"-"`
}

// DestinationLabelMatch identifies the destination found by its label code.
// Numeric fields preserve exact text and distinguish null/absence from zero.
type DestinationLabelMatch struct {
	ID              *json.Number    `json:"destination_id"`
	UUID            string          `json:"destination_uuid"`
	RouteName       string          `json:"route_name"`
	RouteID         string          `json:"route_id"`
	ScheduledFor    *json.Number    `json:"scheduled_for"`
	Address         string          `json:"destination_address"`
	SequenceNo      *json.Number    `json:"sequence_no"`
	AssignedDriver  string          `json:"assigned_user_driver"`
	MemberID        *json.Number    `json:"member_id"`
	AssignedVehicle string          `json:"assigned_vehicle"`
	VehicleID       string          `json:"vehicle_id"`
	TrackingNumber  string          `json:"tracking_number"`
	LabelCode       string          `json:"label_code"`
	Path            string          `json:"path"`
	Raw             json.RawMessage `json:"-"`
}

// DestinationColumns contains the configured/default order and column groups.
// Array ordering, duplicates and empty arrays are retained as returned.
type DestinationColumns struct {
	Categories   []DestinationColumnCategory `json:"categories"`
	Order        []string                    `json:"order"`
	DefaultOrder []string                    `json:"default_order"`
	Raw          json.RawMessage             `json:"-"`
}

// DestinationColumnCategory groups the available destination columns.
type DestinationColumnCategory struct {
	Category string              `json:"category"`
	Columns  []DestinationColumn `json:"columns"`
}

// DestinationColumn is an available column's identifier and display title.
type DestinationColumn struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// DestinationFields contains the published field descriptors and complete JSON.
type DestinationFields struct {
	Fields []DestinationField `json:"fields"`
	Raw    json.RawMessage    `json:"-"`
}

// DestinationField describes a destination field without inferring its meaning.
type DestinationField struct {
	Label string `json:"label"`
	Value string `json:"value"`
	Kind  string `json:"kind"`
	Type  string `json:"type"`
}

// OrderDestinations contains the items associated with one order UUID.
// Raw retains all fields, including unfamiliar item properties and metadata.
type OrderDestinations struct {
	Items []DestinationRecord `json:"items"`
	Raw   json.RawMessage     `json:"-"`
}

// GetDestination reads one v5 destination by numeric ID. It is separate from
// Service.GetAddress, which uses the legacy v4 address endpoint.
func (s *V5Service) GetDestination(id int64) (*DestinationDetails, error) {
	if id <= 0 {
		return nil, errors.New("routing: a positive destination ID is required")
	}
	result := &DestinationDetails{}
	raw, err := s.readDestination(destinationEndpoint+"/"+strconv.FormatInt(id, 10), nil, result)
	if err != nil {
		return nil, err
	}
	result.Raw = raw
	return result, nil
}

// GetDestinationByLabelCode reads the sorting lookup for one nonempty label.
// The label is encoded as a query value, without modifying or normalizing it.
func (s *V5Service) GetDestinationByLabelCode(label string) (*DestinationLabelMatch, error) {
	if label == "" {
		return nil, errors.New("routing: a label code is required")
	}
	result := &DestinationLabelMatch{}
	raw, err := s.readDestination(destinationEndpoint+"/sorting", url.Values{"label_code": {label}}, result)
	if err != nil {
		return nil, err
	}
	result.Raw = raw
	return result, nil
}

// GetDestinationColumns reads one nonempty columns configurator key. It does
// not save an order or alter the existing EditDestinationColumns behavior.
func (s *V5Service) GetDestinationColumns(key string) (*DestinationColumns, error) {
	if key == "" {
		return nil, errors.New("routing: a columns configurator key is required")
	}
	result := &DestinationColumns{}
	raw, err := s.readDestination(destinationEndpoint+"/columns", url.Values{"columns_configurator_key": {key}}, result)
	if err != nil {
		return nil, err
	}
	result.Raw = raw
	return result, nil
}

// GetDestinationFields reads the destination list's field descriptors.
func (s *V5Service) GetDestinationFields() (*DestinationFields, error) {
	result := &DestinationFields{}
	raw, err := s.readDestination(destinationEndpoint+"/list/fields", nil, result)
	if err != nil {
		return nil, err
	}
	result.Raw = raw
	return result, nil
}

// GetDestinationsByOrder reads the items for one nonempty order UUID, escaped as
// one path segment. It makes no follow-up requests or inferred pagination calls.
func (s *V5Service) GetDestinationsByOrder(orderUUID string) (*OrderDestinations, error) {
	if orderUUID == "" || orderUUID == "." || orderUUID == ".." {
		return nil, errors.New("routing: an order UUID is required")
	}
	result := &OrderDestinations{}
	raw, err := s.readDestination(destinationEndpoint+"/order/"+url.PathEscape(orderUUID), nil, result)
	if err != nil {
		return nil, err
	}
	result.Raw = raw
	return result, nil
}

// All five readers use the existing v5 transport: API-key-only authentication,
// configured base/client, successful HTTP status and a bodyless GET. Redirects
// are refused. The full object is validated before returning any partial model.
func (s *V5Service) readDestination(path string, query url.Values, result interface{}) ([]byte, error) {
	raw, err := s.v5JSONRequest(http.MethodGet, path, query, nil)
	if err != nil {
		return nil, &destinationReadError{err}
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, errors.New("routing: expected a destination response object")
	}
	if err := json.Unmarshal(raw, result); err != nil {
		return nil, &destinationReadError{err}
	}
	return raw, nil
}

type destinationReadError struct{ cause error }

func (err *destinationReadError) Error() string { return "routing: destination read failed" }
func (err *destinationReadError) Unwrap() error { return err.cause }
func (err *destinationReadError) Timeout() bool {
	var timeout interface{ Timeout() bool }
	return errors.As(err.cause, &timeout) && timeout.Timeout()
}
