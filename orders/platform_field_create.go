package orders

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"

	"github.com/route4me/route4me-go-sdk"
)

// PlatformCustomFieldCreate contains the writable fields of a new UUID-based
// definition. Name is sent on creation. Nil pointers omit fields.
type PlatformCustomFieldCreate struct {
	Name *string `json:"order_custom_field_name,omitempty"`
	PlatformCustomFieldParams
}

// CreatePlatformCustomField posts a definition to the Orders Platform
// collection and returns the created field from the data envelope.
func (s *V5Service) CreatePlatformCustomField(field *PlatformCustomFieldCreate) (*PlatformCustomField, error) {
	if field == nil {
		return nil, errors.New("orders: platform custom field parameters are required")
	}
	body, err := s.sendPlatformJSON(http.MethodPost, platformCustomFieldsEndpoint, field)
	if err != nil {
		return nil, err
	}
	var response struct {
		Data *PlatformCustomField `json:"data"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, err
	}
	if response.Data == nil {
		return nil, errors.New("orders: expected the created platform field in data")
	}
	return response.Data, nil
}

// PlatformHTTPError retains an unsuccessful platform response without
// including its body or the request credentials in the error message.
type PlatformHTTPError struct {
	StatusCode int
	Body       []byte
}

func (err *PlatformHTTPError) Error() string {
	return "orders: platform HTTP status " + strconv.Itoa(err.StatusCode)
}

func (err *PlatformHTTPError) Unwrap() error { return route4me.InvalidStatusCode }

type platformRequestError struct{ cause error }

func (err *platformRequestError) Error() string { return "orders: platform request failed" }
func (err *platformRequestError) Unwrap() error { return err.cause }

func (s *V5Service) sendPlatformJSON(method, path string, input interface{}) ([]byte, error) {
	return s.sendPlatformJSONQuery(method, path, input, nil)
}

func (s *V5Service) sendPlatformJSONQuery(method, path string, input interface{}, organizationAPIKey *string) ([]byte, error) {
	body, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequest(method, s.Client.BaseURL+path, bytes.NewReader(body))
	if err != nil {
		return nil, &platformRequestError{cause: err}
	}
	request.GetBody = nil
	request.URL.RawQuery = "api_key=" + url.QueryEscape(s.Client.APIKey)
	if organizationAPIKey != nil {
		request.URL.RawQuery += "&organization_api_key=" + url.QueryEscape(*organizationAPIKey)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	client := *s.Client.Client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(request)
	if err != nil {
		return nil, &platformRequestError{cause: err}
	}
	defer response.Body.Close()
	payload, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, &PlatformHTTPError{StatusCode: response.StatusCode, Body: payload}
	}
	return payload, nil
}
