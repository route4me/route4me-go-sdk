package routing

import (
	"encoding/json"
	"errors"
	"net/http"
)

// DestinationList contains one destination-list response. Raw items preserve
// field projections, exact numbers, flags and extended fields. Raw retains the
// complete envelope, including any pagination or grouping metadata.
type DestinationList struct {
	Items []json.RawMessage `json:"items"`
	Raw   json.RawMessage   `json:"-"`
}

// DestinationSequenceCoordinate is one coordinate submitted for sequencing.
// Both fields are always emitted, including zero; no float32 rounding is used.
type DestinationSequenceCoordinate struct {
	Latitude  float64 `json:"lat"`
	Longitude float64 `json:"lng"`
}

// DestinationSequenceResult retains the returned coordinate indices in their original
// order. Raw preserves the complete response. The SDK does not apply the sequence
// to an existing route or infer an index base from these values.
type DestinationSequenceResult struct {
	OptimizedSequence []int64         `json:"optimized_sequence"`
	Raw               json.RawMessage `json:"-"`
}

// GetDestinationsList posts a JSON object to /api/v5.0/route-destinations/list.
// Published body fields include filters, order_by, page, per_page, group_by,
// timezone, fields and route (nested route filters). Raw JSON preserves exact
// filter values, explicit zeros/false/empty arrays, field order and omission.
// The reference documents filters as required; filter semantics and pagination
// ranges are left to API validation, without adding defaults to the object.
// Nil, null, malformed and non-object requests fail before transport.
//
// This retrieves one response using the configured v5 host, timeout and transport.
// Authentication is the api_key query parameter; pagination stays in the body.
// Redirects are refused. The SDK copies the input before sending it and makes no
// inferred pagination calls. Existing destination GET readers remain separate.
func (s *V5Service) GetDestinationsList(request json.RawMessage) (*DestinationList, error) {
	if !isJSONObject(request) {
		return nil, errors.New("routing: a destination-list JSON object is required")
	}
	result := &DestinationList{}
	raw, err := s.postDestination("/list", append([]byte(nil), request...), result)
	if err != nil {
		return nil, err
	}
	result.Raw = raw
	return result, nil
}

// GetDestinationSequence calculates a sequence for a nonempty coordinate list
// using POST /api/v5.0/route-destinations/sequence. The body contains only the
// coordinates array; no route is selected or updated. Input order, duplicates
// and explicit zero coordinates are retained. Nil/empty inputs and non-finite
// coordinates fail before transport. HTTP and client behavior match the list
// operation; the returned optimized_sequence is not fetched or applied elsewhere.
func (s *V5Service) GetDestinationSequence(coordinates []DestinationSequenceCoordinate) (*DestinationSequenceResult, error) {
	if len(coordinates) == 0 {
		return nil, errors.New("routing: at least one coordinate is required")
	}
	payload, err := json.Marshal(struct {
		Coordinates []DestinationSequenceCoordinate `json:"coordinates"`
	}{Coordinates: coordinates})
	if err != nil {
		return nil, &destinationReadError{err}
	}
	var wire struct {
		OptimizedSequence []*int64 `json:"optimized_sequence"`
	}
	raw, err := s.postDestination("/sequence", payload, &wire)
	if err != nil {
		return nil, err
	}
	result := &DestinationSequenceResult{Raw: raw}
	if wire.OptimizedSequence != nil {
		result.OptimizedSequence = make([]int64, len(wire.OptimizedSequence))
		for index, value := range wire.OptimizedSequence {
			if value == nil {
				return nil, errors.New("routing: sequence indices must be integers")
			}
			result.OptimizedSequence[index] = *value
		}
	}
	return result, nil
}

func (s *V5Service) postDestination(suffix string, payload []byte, result interface{}) ([]byte, error) {
	raw, err := s.v5JSONRequest(http.MethodPost, destinationEndpoint+suffix, nil, payload)
	if err != nil {
		return nil, &destinationReadError{err}
	}
	if !isJSONObject(raw) {
		return nil, errors.New("routing: expected a destination response object")
	}
	if err := json.Unmarshal(raw, result); err != nil {
		return nil, &destinationReadError{err}
	}
	return raw, nil
}
