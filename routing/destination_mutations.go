package routing

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"

	"github.com/route4me/route4me-go-sdk"
)

const destinationEndpoint = "/api/v5.0/route-destinations"

// DestinationVisitRequest contains the single-object collection PUT fields.
// IsVisited always sends true or false. Nil coordinates are omitted; pointers
// preserve explicit zero and exact decimal text without assigning an omitted
// position to zero. This request does not describe a bulk update.
type DestinationVisitRequest struct {
	RouteID       string       `json:"route_id"`
	DestinationID int64        `json:"route_destination_id"`
	IsVisited     bool         `json:"is_visited"`
	Latitude      *json.Number `json:"lat,omitempty"`
	Longitude     *json.Number `json:"lng,omitempty"`
}

// DestinationMutationResult retains the returned destination resource.
// Raw preserves all fields, including custom data and other destination details.
// Numeric IDs and coordinates retain their exact text; a missing/null visit
// flag is separate from false. No success or deletion count is inferred.
type DestinationMutationResult struct {
	ID         json.Number     `json:"route_destination_id"`
	RouteID    string          `json:"route_id"`
	MemberID   *json.Number    `json:"member_id"`
	IsVisited  *bool           `json:"is_visited"`
	Latitude   *json.Number    `json:"dst_lat"`
	Longitude  *json.Number    `json:"dst_lng"`
	Raw        json.RawMessage `json:"-"`
	StatusCode int             `json:"-"`
	Header     http.Header     `json:"-"`
}

// DeleteDestination sends the published bodyless DELETE for one numeric
// destination ID and returns the deleted resource. It is distinct from the
// legacy Service.DeleteAddress and multipart Service.DeleteRouteDestinations.
// The configured v5 host/client is preserved, and no redirect or follow-up is
// performed. The schema specifies HTTP 200 with a destination object.
func (s *V5Service) DeleteDestination(id int64) (*DestinationMutationResult, error) {
	if id <= 0 {
		return nil, errors.New("routing: a positive destination ID is required")
	}
	return s.destinationMutation(http.MethodDelete, destinationEndpoint+"/"+strconv.FormatInt(id, 10), nil)
}

// SetDestinationVisited sends the cURL single-object PUT to the collection
// endpoint. It selects the destination by route_id and route_destination_id in
// the JSON body, retaining explicit false and optional coordinates. It does not
// update a batch, use PATCH /mark_visited, or call the separate stop-status API.
func (s *V5Service) SetDestinationVisited(input *DestinationVisitRequest) (*DestinationMutationResult, error) {
	if input == nil || input.RouteID == "" || input.DestinationID <= 0 {
		return nil, errors.New("routing: a route ID and positive destination ID are required")
	}
	payload, err := json.Marshal(input)
	if err != nil {
		return nil, &destinationMutationError{err}
	}
	return s.destinationMutation(http.MethodPut, destinationEndpoint, payload)
}

// DestinationMutationHTTPError retains an unsuccessful response and copied
// headers without including response values or the credential-bearing URL in
// the ordinary error text.
type DestinationMutationHTTPError struct {
	StatusCode int
	Body       []byte
	Header     http.Header
}

func (err *DestinationMutationHTTPError) Error() string {
	return fmt.Sprintf("routing: destination mutation HTTP status %d", err.StatusCode)
}
func (err *DestinationMutationHTTPError) Unwrap() error { return route4me.InvalidStatusCode }

type destinationMutationError struct{ cause error }

func (err *destinationMutationError) Error() string { return "routing: destination request failed" }
func (err *destinationMutationError) Unwrap() error { return err.cause }
func (err *destinationMutationError) Timeout() bool {
	var timeout interface{ Timeout() bool }
	return errors.As(err.cause, &timeout) && timeout.Timeout()
}

func (s *V5Service) destinationMutation(method, path string, payload []byte) (*DestinationMutationResult, error) {
	var body io.Reader
	if payload != nil {
		// No GetBody replay function is installed for these mutation requests.
		body = io.NopCloser(bytes.NewReader(payload))
	}
	request, err := http.NewRequest(method, s.Client.BaseURL+path, body)
	if err != nil {
		return nil, &destinationMutationError{err}
	}
	request.URL.RawQuery = "api_key=" + url.QueryEscape(s.Client.APIKey)
	request.Header.Set("Accept", "application/json")
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
		request.ContentLength = int64(len(payload))
	}
	client := *s.Client.Client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(request)
	if err != nil {
		return nil, &destinationMutationError{err}
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, &destinationMutationError{err}
	}
	if response.StatusCode != http.StatusOK {
		return nil, &DestinationMutationHTTPError{StatusCode: response.StatusCode, Body: data, Header: response.Header.Clone()}
	}
	var result *DestinationMutationResult
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, &destinationMutationError{err}
	}
	if result == nil {
		return nil, errors.New("routing: expected a destination resource object")
	}
	result.Raw, result.StatusCode, result.Header = data, response.StatusCode, response.Header.Clone()
	return result, nil
}
