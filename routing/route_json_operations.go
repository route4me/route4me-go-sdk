package routing

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/utils"
)

// RouteJSONResponse retains the original response, including unknown fields and
// exact numbers. Body may be partial on a read error; Headers is a separate copy.
type RouteJSONResponse struct {
	Body       []byte
	StatusCode int
	Headers    http.Header
}

// RouteDuplicationResult is the acknowledgment from the JSON duplication API.
// Status reports application success independently of the HTTP status.
type RouteDuplicationResult struct {
	Status            bool     `json:"status"`
	RouteIDs          []string `json:"route_ids"`
	RouteJSONResponse `json:"-"`
}

// RouteOptimizationResult is the acknowledgment from JSON-array merging and
// bodyless POST duplication.
// OptimizationProblemID is returned directly, without fetching a route.
type RouteOptimizationResult struct {
	Success               bool   `json:"success"`
	OptimizationProblemID string `json:"optimization_problem_id"`
	RouteJSONResponse     `json:"-"`
}

// RouteJSONHTTPError reports an unexpected HTTP status. The method also returns the
// original response; the error string does not include its body or request URL.
type RouteJSONHTTPError struct{ StatusCode int }

func (err *RouteJSONHTTPError) Error() string {
	return fmt.Sprintf("routing: JSON route operation HTTP status %d", err.StatusCode)
}
func (err *RouteJSONHTTPError) Unwrap() error { return route4me.InvalidStatusCode }

type routeJSONRequestError struct{ cause error }

func (err *routeJSONRequestError) Error() string { return "routing: JSON route operation failed" }
func (err *routeJSONRequestError) Unwrap() error { return err.cause }

// DuplicateRoutes sends the .NET JSON variant: POST /api.v4/route.php with
// duplicate_routes_id as an array of strings. Nil omits that property, matching
// the reference's default-value omission; a non-nil empty slice sends []. No
// clearing or success semantics are inferred for either empty request shape.
// String contents, order and duplicates are retained. Status false is returned
// in the acknowledgment without being converted to an HTTP error.
//
// Configure Client.BaseURL as https://api.route4me.com for the published host,
// or provide a custom base URL. Only api_key is added to the query. The configured
// transport and timeout are preserved, redirects are refused, and no replayable
// body or follow-up request is provided. Existing DuplicateRoute is unchanged.
func (s *Service) DuplicateRoutes(routeIDs []string) (*RouteDuplicationResult, error) {
	request := struct {
		RouteIDs *[]string `json:"duplicate_routes_id,omitempty"`
	}{}
	if routeIDs != nil {
		request.RouteIDs = &routeIDs
	}
	response, err := s.routeJSONOperation(routeEndpoint, "", request)
	if response == nil {
		return nil, err
	}
	result := &RouteDuplicationResult{RouteJSONResponse: *response}
	if err != nil {
		return result, err
	}
	if err := decodeRouteOperationObject(response.Body, result); err != nil {
		return result, err
	}
	return result, nil
}

// MergeRoutesJSON sends the Node variant: POST /actions/merge_routes.php with
// the string array as the entire JSON body. Nil is rejected, while an explicit
// empty slice sends []. IDs are not split, trimmed, sorted or deduplicated.
// The response must contain success (boolean) and optimization_problem_id
// (string). A false success returns the result with utils.ErrOperationFailed;
// a true success returns the identifier as supplied, even if empty.
// Host, authentication, redirect and ownership behavior match DuplicateRoutes.
// Existing MergeRoutes, which sends form fields, is unchanged.
func (s *Service) MergeRoutesJSON(routeIDs []string) (*RouteOptimizationResult, error) {
	if routeIDs == nil {
		return nil, errors.New("routing: a non-nil route ID array is required for JSON merge")
	}
	response, err := s.routeJSONOperation(mergeRoutesEndpoint, "", routeIDs)
	return decodeRouteOptimizationResult(response, err)
}

// DuplicateRoutePOST sends the Node bodyless POST /actions/duplicate_route.php
// with route_id and to=none in the query. It returns the optimization problem
// identifier in the acknowledgment without a subsequent lookup. The original
// DuplicateRoute uses GET and resolves a route ID through an additional request.
// Host, authentication, redirect and ownership behavior match DuplicateRoutes;
// acknowledgment validation and application failures match MergeRoutesJSON.
func (s *Service) DuplicateRoutePOST(routeID string) (*RouteOptimizationResult, error) {
	query := "&route_id=" + url.QueryEscape(routeID) + "&to=none"
	response, err := s.routeJSONOperation(duplicateRouteEndpoint, query, nil)
	return decodeRouteOptimizationResult(response, err)
}

func decodeRouteOptimizationResult(response *RouteJSONResponse, err error) (*RouteOptimizationResult, error) {
	if response == nil {
		return nil, err
	}
	result := &RouteOptimizationResult{RouteJSONResponse: *response}
	if err != nil {
		return result, err
	}
	var fields struct {
		Success               *bool   `json:"success"`
		OptimizationProblemID *string `json:"optimization_problem_id"`
	}
	if err := decodeRouteOperationObject(response.Body, &fields); err != nil {
		return result, err
	}
	if fields.Success == nil || fields.OptimizationProblemID == nil {
		return result, errors.New("routing: route operation response requires success and optimization_problem_id")
	}
	result.Success, result.OptimizationProblemID = *fields.Success, *fields.OptimizationProblemID
	if !result.Success {
		return result, utils.ErrOperationFailed
	}
	return result, nil
}

func decodeRouteOperationObject(data []byte, destination interface{}) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return errors.New("routing: expected a JSON route operation object")
	}
	if err := json.Unmarshal(data, destination); err != nil {
		return &routeJSONRequestError{cause: err}
	}
	return nil
}

func (s *Service) routeJSONOperation(endpoint, query string, input interface{}) (*RouteJSONResponse, error) {
	var body io.Reader
	if input != nil {
		data, err := json.Marshal(input)
		if err != nil {
			return nil, &routeJSONRequestError{cause: err}
		}
		body = bytes.NewReader(data)
	}
	request, err := http.NewRequest(http.MethodPost, s.Client.BaseURL+endpoint, body)
	if err != nil {
		return nil, &routeJSONRequestError{cause: err}
	}
	request.GetBody = nil
	request.URL.RawQuery = "api_key=" + url.QueryEscape(s.Client.APIKey) + query
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", "application/json")
	return s.doRouteJSONRequest(request)
}

func (s *Service) doRouteJSONRequest(request *http.Request) (*RouteJSONResponse, error) {
	client := *s.Client.Client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(request)
	if err != nil {
		return nil, &routeJSONRequestError{cause: err}
	}
	defer response.Body.Close()
	result := &RouteJSONResponse{StatusCode: response.StatusCode, Headers: response.Header.Clone()}
	result.Body, err = io.ReadAll(response.Body)
	if err != nil {
		return result, &routeJSONRequestError{cause: err}
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return result, &RouteJSONHTTPError{StatusCode: response.StatusCode}
	}
	return result, nil
}
