package vehicles

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"github.com/route4me/route4me-go-sdk"
)

// BulkResponse retains the HTTP 202 acknowledgment of a vehicle bulk request.
// Body is the complete JSON object, including unknown fields and exact numbers.
// Headers is an independent copy of the response headers. Neither the status nor
// the payload is interpreted as completion; no job is polled automatically.
type BulkResponse struct {
	StatusCode int
	Body       json.RawMessage
	Headers    http.Header
}

// BulkActivate submits an asynchronous activation request for the supplied IDs.
// Nil or empty IDs omit the selection, as supported by the published API client;
// the server determines the scope of an omitted selection.
func (s *V5Service) BulkActivate(ids []string) (*BulkResponse, error) {
	return s.bulkVehicleIDs("activate", ids)
}

// BulkDeactivate submits an asynchronous deactivation request. Nil or empty IDs
// omit the selection; its scope is determined by the server.
func (s *V5Service) BulkDeactivate(ids []string) (*BulkResponse, error) {
	return s.bulkVehicleIDs("deactivate", ids)
}

// BulkDelete submits an asynchronous deletion request for a nonempty ID list.
func (s *V5Service) BulkDelete(ids []string) (*BulkResponse, error) {
	if len(ids) == 0 {
		return nil, errors.New("vehicles: at least one vehicle ID is required for bulk deletion")
	}
	return s.bulkVehicleIDs("delete", ids)
}

// BulkRestore submits an asynchronous restoration request. Nil or empty IDs
// omit the selection; its scope is determined by the server.
func (s *V5Service) BulkRestore(ids []string) (*BulkResponse, error) {
	return s.bulkVehicleIDs("restore", ids)
}

func (s *V5Service) bulkVehicleIDs(operation string, ids []string) (*BulkResponse, error) {
	endpoint := v5VehiclesEndpoint + "/bulk/" + operation
	if len(ids) > 0 {
		query := make(url.Values, len(ids))
		for index, id := range ids {
			query.Set("vehicle_ids["+strconv.Itoa(index)+"]", id)
		}
		endpoint += "?" + query.Encode()
	}
	return s.bulkRequest(endpoint, nil)
}

func (s *V5Service) bulkRequest(endpoint string, input interface{}) (*BulkResponse, error) {
	body, status, headers, err := s.Client.DoNoDecodeWithHeaders(http.MethodPost, endpoint, input)
	if err != nil && err != route4me.InvalidStatusCode {
		return nil, err
	}
	if status != http.StatusAccepted {
		return nil, &HTTPError{StatusCode: status, Body: body}
	}
	var object *struct{}
	if err := json.Unmarshal(body, &object); err != nil {
		return nil, err
	}
	if object == nil {
		return nil, errors.New("vehicles: expected a bulk acknowledgment object")
	}
	return &BulkResponse{StatusCode: status, Body: json.RawMessage(body[:len(body):len(body)]), Headers: headers}, nil
}
