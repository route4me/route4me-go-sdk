package routing

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"

	"github.com/route4me/route4me-go-sdk"
)

const deleteRouteDestinationsEndpoint = "/actions/route/delete_route_destination.php"

// RouteDestinationDeleteResult retains the complete response, or partial Body
// on a read failure. Headers is an independent copy. No deletion count or
// application-level success is inferred from the HTTP status or raw body.
type RouteDestinationDeleteResult struct {
	Body       []byte
	StatusCode int
	Headers    http.Header
}

// RouteDestinationDeleteHTTPError reports a status outside the published PHP
// client's accepted 200, 201, 202 and 204 statuses. The result retains the body.
type RouteDestinationDeleteHTTPError struct{ StatusCode int }

func (err *RouteDestinationDeleteHTTPError) Error() string {
	return fmt.Sprintf("routing: destination deletion HTTP status %d", err.StatusCode)
}

func (err *RouteDestinationDeleteHTTPError) Unwrap() error { return route4me.InvalidStatusCode }

type routeDestinationDeleteRequestError struct{ cause error }

func (err *routeDestinationDeleteRequestError) Error() string {
	return "routing: destination deletion request failed"
}

func (err *routeDestinationDeleteRequestError) Unwrap() error { return err.cause }

// DeleteRouteDestinations submits destination IDs as one multipart CSV field
// to POST /actions/route/delete_route_destination.php. Integer width, order and
// duplicates are preserved. At least one ID is required. The endpoint validates
// ID semantics; the SDK does not sort, deduplicate or convert through floats.
// The published PHP host is https://api.route4me.com; this method uses the
// configured Client.BaseURL, API key, transport and timeout. It sends api_key
// and format=json in the query and Accept: application/json.
// The response has no endpoint-specific schema in the cited client, so Body is
// returned unchanged, including empty or non-JSON content. HTTP acceptance does
// not establish application success. The SDK refuses redirects and does not
// retry or provide a replayable request body. Existing DeleteAddress is separate.
func (s *Service) DeleteRouteDestinations(destinationIDs []int64) (*RouteDestinationDeleteResult, error) {
	if len(destinationIDs) == 0 {
		return nil, errors.New("routing: at least one route destination ID is required")
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormField("route_destination_ids")
	if err != nil {
		return nil, err
	}
	var scratch [21]byte
	for index, id := range destinationIDs {
		value := scratch[:0]
		if index != 0 {
			value = append(value, ',')
		}
		value = strconv.AppendInt(value, id, 10)
		if _, err := part.Write(value); err != nil {
			return nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	request, err := http.NewRequest(http.MethodPost, s.Client.BaseURL+deleteRouteDestinationsEndpoint, &body)
	if err != nil {
		return nil, &routeDestinationDeleteRequestError{cause: err}
	}
	request.GetBody = nil
	request.URL.RawQuery = "api_key=" + url.QueryEscape(s.Client.APIKey) + "&format=json"
	request.Header.Set("Content-Type", writer.FormDataContentType())
	request.Header.Set("Accept", "application/json")
	client := *s.Client.Client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(request)
	if err != nil {
		return nil, &routeDestinationDeleteRequestError{cause: err}
	}
	defer response.Body.Close()
	result := &RouteDestinationDeleteResult{StatusCode: response.StatusCode, Headers: response.Header.Clone()}
	result.Body, err = io.ReadAll(response.Body)
	if err != nil {
		return result, &routeDestinationDeleteRequestError{cause: err}
	}
	switch response.StatusCode {
	case http.StatusOK, http.StatusCreated, http.StatusAccepted, http.StatusNoContent:
		return result, nil
	default:
		return result, &RouteDestinationDeleteHTTPError{StatusCode: response.StatusCode}
	}
}
