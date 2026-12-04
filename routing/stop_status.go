package routing

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
)

// StopStatusResult is the acknowledgment returned by the v5 route stop status endpoint.
// StatusCode is the optional value in the JSON body.
type StopStatusResult struct {
	Status              bool `json:"status"`
	StatusCode          *int `json:"status_code"`
	IsSuccessStatusCode bool `json:"is_success_status_code"`
}

type stopStatusRequestError struct{ cause error }

func (err *stopStatusRequestError) Error() string { return "routing: stop status request failed" }
func (err *stopStatusRequestError) Unwrap() error { return err.cause }

// SetStopStatus submits one status for the given destination IDs, in caller order.
// Documented status values are Skipped, Completed, Failed and Empty.
// The request is sent once. A redirect is returned as a RouteStatusHTTPError.
func (s *RouteStatusService) SetStopStatus(destinationIDs []int64, status string) (*StopStatusResult, error) {
	if len(destinationIDs) == 0 || status == "" {
		return nil, errors.New("routing: destination IDs and a stop status are required")
	}
	payload, err := json.Marshal(struct {
		DestinationIDs []int64 `json:"destination_ids"`
		Status         string  `json:"status"`
	}{destinationIDs, status})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodPost, s.Client.BaseURL+"/api/v5.0/route-stop-status", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.URL.RawQuery = url.Values{"api_key": {s.Client.APIKey}}.Encode()
	req.Header.Set("Content-Type", "application/json")
	body, err := sendStopStatusRequest(s.Client.Client, req)
	if err != nil {
		return nil, err
	}
	var result *StopStatusResult
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errors.New("routing: expected a stop status acknowledgment")
	}
	return result, nil
}

func sendStopStatusRequest(configured *http.Client, req *http.Request) ([]byte, error) {
	client := *configured
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Do(req)
	if err != nil {
		return nil, &stopStatusRequestError{cause: err}
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, &RouteStatusHTTPError{StatusCode: resp.StatusCode, Body: body}
	}
	return body, nil
}
