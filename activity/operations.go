package activity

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

// RawResponse retains an activity operation's status, copied headers and exact
// body, including partial bytes on a read failure. OA responses can contain
// credentials and personal data; callers should not log the body. HTTP success
// does not establish an application result or imply that all pages were read.
type RawResponse struct {
	StatusCode int
	Header     http.Header
	Body       []byte
}

// OperationHTTPError reports an unexpected HTTP status without rendering the
// response contents or request URL. Raw-response methods also return the body.
type OperationHTTPError struct{ StatusCode int }

func (err *OperationHTTPError) Error() string {
	return fmt.Sprintf("activity: HTTP status %d", err.StatusCode)
}

func (err *OperationHTTPError) Unwrap() error { return route4me.InvalidStatusCode }

type operationRequestError struct{ cause error }

func (err *operationRequestError) Error() string { return "activity: request failed" }
func (err *operationRequestError) Unwrap() error { return err.cause }

// CustomActivityParams is the canonical custom-activity JSON body. All three
// fields are sent, including empty strings; the API validates their semantics.
// RouteID is a route ID, not the legacy Activity.RouteID destination field.
type CustomActivityParams struct {
	RouteID string       `json:"route_id"`
	Type    ActivityType `json:"activity_type"`
	Message string       `json:"activity_message"`
}

// LogCustomActivity posts canonical JSON to /api.v4/activity_feed.php, using the
// configured host and API key. The published host is https://api.route4me.com.
// A default route4me.Client keeps its historical www.route4me.com host; select
// the published host explicitly with route4me.NewClientWithOptions.
// A 200 response must contain status:true. Existing Log and Activity serialization
// remain unchanged; the uncorroborated legacy POST path is not used as fallback.
func (s *Service) LogCustomActivity(params *CustomActivityParams) error {
	if params == nil {
		return errors.New("activity: custom activity fields are required")
	}
	body, err := json.Marshal(params)
	if err != nil {
		return err
	}
	result, err := sendOperation(s.Client, http.MethodPost, logEndpoint, nil, body)
	if err != nil {
		return err
	}
	if result.StatusCode != http.StatusOK {
		return &OperationHTTPError{StatusCode: result.StatusCode}
	}
	var status utils.StatusResponse
	if err := json.Unmarshal(result.Body, &status); err != nil {
		return err
	}
	if !status.Status {
		return utils.ErrOperationFailed
	}
	return nil
}

// Requests retain the configured transport and timeout. A private client copy
// refuses redirects; this helper adds no retry, fallback or authentication call.
func sendOperation(configured *route4me.Client, method, path string, query url.Values, body []byte) (*RawResponse, error) {
	if configured.APIKey == "" {
		return nil, errors.New("activity: an API key is required")
	}
	request, err := http.NewRequest(method, configured.BaseURL+path, bytes.NewReader(body))
	if err != nil {
		return nil, &operationRequestError{cause: err}
	}
	request.GetBody = nil
	if query == nil {
		request.URL.RawQuery = "api_key=" + url.QueryEscape(configured.APIKey)
	} else {
		query.Set("api_key", configured.APIKey)
		request.URL.RawQuery = query.Encode()
	}
	request.Header.Set("Accept", "application/json")
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	client := *configured.Client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(request)
	if err != nil {
		return nil, &operationRequestError{cause: err}
	}
	defer response.Body.Close()
	result := &RawResponse{StatusCode: response.StatusCode, Header: response.Header.Clone()}
	result.Body, err = io.ReadAll(response.Body)
	if err != nil {
		return result, &operationRequestError{cause: err}
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return result, &OperationHTTPError{StatusCode: response.StatusCode}
	}
	return result, nil
}
