package routing

import (
	"io"
	"net/http"
	"net/url"
	"strings"
)

// RouteRenameResult retains the rename action's nullable acknowledgment fields
// and complete HTTP response. Success is not inferred from the HTTP status;
// false, null and absent remain distinguishable through the fields and Body.
type RouteRenameResult struct {
	Success           *bool   `json:"success"`
	Error             *string `json:"error"`
	RouteJSONResponse `json:"-"`
}

// RenameRoute sends the Java action variant: POST /actions/route/rename_route.php
// with UTF-8 URL-encoded route_id and route_name form fields. Both are always
// emitted, even when empty, without trimming or normalization. The query contains
// only api_key and format=json. This is separate from the JSON UpdateRoute APIs.
//
// Configure Client.BaseURL as https://api.route4me.com for the published host,
// or use a custom base URL. The configured transport and timeout are preserved.
// Redirects are refused and the body is not replayable. Successful HTTP statuses
// require an acknowledgment object; false success is returned without a new
// application error. Body, status and headers are retained on HTTP/read failures.
func (s *Service) RenameRoute(routeID, routeName string) (*RouteRenameResult, error) {
	payload := url.Values{"route_id": {routeID}, "route_name": {routeName}}.Encode()
	request, err := http.NewRequest(http.MethodPost, s.Client.BaseURL+"/actions/route/rename_route.php", strings.NewReader(payload))
	if err != nil {
		return nil, &routeJSONRequestError{cause: err}
	}
	request.GetBody = nil
	request.URL.RawQuery = "api_key=" + url.QueryEscape(s.Client.APIKey) + "&format=json"
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
	client := *s.Client.Client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(request)
	if err != nil {
		return nil, &routeJSONRequestError{cause: err}
	}
	defer response.Body.Close()
	result := &RouteRenameResult{RouteJSONResponse: RouteJSONResponse{StatusCode: response.StatusCode, Headers: response.Header.Clone()}}
	result.Body, err = io.ReadAll(response.Body)
	if err != nil {
		return result, &routeJSONRequestError{cause: err}
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return result, &RouteJSONHTTPError{StatusCode: response.StatusCode}
	}
	if err := decodeRouteOperationObject(result.Body, result); err != nil {
		return result, err
	}
	return result, nil
}
