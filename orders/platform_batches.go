package orders

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
)

const platformBatchEndpoint = "/api/v5.0/orders-platform"

// PlatformOrderFields retains an Orders Platform record's JSON properties.
// Request callers choose writable fields supported by their API; fields are not
// renamed or coerced. Missing keys are omitted, while explicit zero, false,
// empty, null, nested values and full-width numbers retain their JSON meaning.
// The v4 Order model and its existing methods are unchanged.
type PlatformOrderFields map[string]json.RawMessage

// PlatformBatchOptions supplies the optional organization API key documented
// in the query for batch creation and filter updates. Nil omits the field; a
// non-nil pointer retains an explicit empty string. This differs from the
// organization_api_key body field on PlatformBatchUpdateRequest.
type PlatformBatchOptions struct {
	OrganizationAPIKey *string
}

// PlatformBatchUpdateRequest applies one shared data object to the selected
// string order IDs. IDs retain caller order, duplicates and exact text. A nil
// or empty ID list and nil Data are rejected before sending. Explicit {} data
// remains valid; no required order property or ID format is inferred.
type PlatformBatchUpdateRequest struct {
	OrderIDs           []string            `json:"order_ids"`
	Data               PlatformOrderFields `json:"data"`
	OrganizationAPIKey *string             `json:"organization_api_key,omitempty"`
}

// PlatformBatchFilterRequest applies shared data using optional search/filter
// objects. Nil criteria are omitted; pointers to empty maps send {}. A pointer
// to a nil map is rejected rather than sending null. Both criteria may be
// omitted, as in the reference request: no restrictive default is supplied.
// Callers must choose the intended scope explicitly. Nil Data is rejected.
type PlatformBatchFilterRequest struct {
	Data    PlatformOrderFields   `json:"data"`
	Search  *PlatformSearchFields `json:"search,omitempty"`
	Filters *PlatformSearchFields `json:"filters,omitempty"`
}

// PlatformBatchStatus retains the acknowledgment object returned by batch
// create, delete and filter update. Missing/null status and async fields are
// nil; explicit false remains distinct. Raw retains the complete JSON body,
// including PHP's success field, job metadata and future properties without
// type assumptions about those additional fields.
// Neither HTTP success nor this acknowledgment proves background completion.
type PlatformBatchStatus struct {
	Status *bool           `json:"status"`
	Async  *bool           `json:"async"`
	Raw    json.RawMessage `json:"-"`
}

// BatchCreatePlatformOrders posts {data:[...]} to the canonical platform batch
// creation endpoint. At least one non-nil record is required as client-side
// validation. No polling or follow-up request is performed.
func (s *V5Service) BatchCreatePlatformOrders(records []PlatformOrderFields, options *PlatformBatchOptions) (*PlatformBatchStatus, error) {
	if len(records) == 0 {
		return nil, errors.New("orders: at least one batch record is required")
	}
	for _, record := range records {
		if record == nil {
			return nil, errors.New("orders: a batch record must be an object")
		}
	}
	input := struct {
		Data []PlatformOrderFields `json:"data"`
	}{Data: records}
	body, err := s.sendPlatformBatch(http.MethodPost, "/batch-create", &input, options)
	if err != nil {
		return nil, err
	}
	return decodePlatformBatchStatus(body)
}

// BatchUpdatePlatformOrders posts selected IDs and shared changes, returning
// the bare order array in server order. Empty [] and null arrays stay distinct.
// Each record retains its raw properties and exact numeric values. The optional
// organization key belongs to the JSON body for this operation, not the query.
func (s *V5Service) BatchUpdatePlatformOrders(input *PlatformBatchUpdateRequest) ([]PlatformOrderFields, error) {
	if input == nil || len(input.OrderIDs) == 0 || input.Data == nil {
		return nil, errors.New("orders: batch update IDs and data are required")
	}
	body, err := s.sendPlatformBatch(http.MethodPost, "/batch-update", input, nil)
	if err != nil {
		return nil, err
	}
	var response []PlatformOrderFields
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, &platformRequestError{cause: err}
	}
	return response, nil
}

// BatchDeletePlatformOrders posts a nonempty string ID list. The acknowledgment
// retains both the documented status and asynchronous variant; no completion
// or automatic retry is inferred. IDs are not converted to numeric values.
func (s *V5Service) BatchDeletePlatformOrders(orderIDs []string) (*PlatformBatchStatus, error) {
	if len(orderIDs) == 0 {
		return nil, errors.New("orders: batch delete IDs are required")
	}
	input := struct {
		OrderIDs []string `json:"order_ids"`
	}{OrderIDs: orderIDs}
	body, err := s.sendPlatformBatch(http.MethodPost, "/batch-delete", &input, nil)
	if err != nil {
		return nil, err
	}
	return decodePlatformBatchStatus(body)
}

// BatchUpdatePlatformOrdersByFilters puts shared changes and optional criteria
// on /orders-platform/batch-update/filter. This is the same endpoint and request
// shape as the .NET BatchUpdateFilter and PHP batchUpdateByFilters references.
// It preserves the acknowledgment rather than interpreting PHP's success field
// or assuming that accepted background work is complete.
func (s *V5Service) BatchUpdatePlatformOrdersByFilters(input *PlatformBatchFilterRequest, options *PlatformBatchOptions) (*PlatformBatchStatus, error) {
	if input == nil || input.Data == nil {
		return nil, errors.New("orders: batch filter update data is required")
	}
	if input.Search != nil && *input.Search == nil || input.Filters != nil && *input.Filters == nil {
		return nil, errors.New("orders: batch criteria must be objects")
	}
	body, err := s.sendPlatformBatch(http.MethodPut, "/batch-update/filter", input, options)
	if err != nil {
		return nil, err
	}
	return decodePlatformBatchStatus(body)
}

func (s *V5Service) sendPlatformBatch(method, suffix string, input interface{}, options *PlatformBatchOptions) ([]byte, error) {
	var query url.Values
	if options != nil && options.OrganizationAPIKey != nil {
		query = url.Values{"organization_api_key": {*options.OrganizationAPIKey}}
	}
	body, err := s.sendPlatformJSONQuery(method, platformBatchEndpoint+suffix, input, query)
	if err != nil {
		var statusError *PlatformHTTPError
		if errors.As(err, &statusError) {
			return nil, err
		}
		return nil, &platformRequestError{cause: err}
	}
	return body, nil
}

func decodePlatformBatchStatus(body []byte) (*PlatformBatchStatus, error) {
	var response *PlatformBatchStatus
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, &platformRequestError{cause: err}
	}
	if response == nil {
		return nil, errors.New("orders: expected a batch acknowledgment object")
	}
	response.Raw = body
	return response, nil
}
