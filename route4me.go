package route4me

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/ioutil"
	"mime/multipart"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"time"

	"github.com/route4me/route4me-go-sdk/utils"
)

const (
	DefaultTimeout time.Duration = time.Minute * 30
	BaseURL                      = "https://www.route4me.com"
)

var InvalidStatusCode = errors.New("Invalid status code")

type Client struct {
	APIKey  string
	Client  *http.Client
	BaseURL string
}

func NewClientWithOptions(APIKey string, timeout time.Duration, baseURL string) *Client {
	return &Client{
		APIKey:  APIKey,
		Client:  &http.Client{Timeout: timeout},
		BaseURL: baseURL,
	}
}

// NewClient creates a route4me client
func NewClient(APIKey string) *Client {
	return NewClientWithOptions(APIKey, DefaultTimeout, BaseURL)
}

func (c *Client) constructBody(data interface{}, body *bytes.Buffer) (string, error) {
	//Check if the data struct has any postform data to pass to the body
	params := utils.StructToURLValues("form", data)
	// if there are no form parameters, it's likely the request is a json
	if len(params) == 0 {
		if err := json.NewEncoder(body).Encode(data); err != nil {
			return "", err
		}
		return "application/json", nil
	}

	//otherwise we encode the form as a multipart form
	w := multipart.NewWriter(body)
	for key, vals := range params {
		for _, v := range vals {
			if err := w.WriteField(key, v); err != nil {
				return "", err
			}
		}
	}
	return w.FormDataContentType(), w.Close()
}

func (c *Client) DoNoDecode(method string, endpoint string, data interface{}) (response []byte, err error) {
	response, status, err := c.DoNoDecodeWithStatus(method, endpoint, data)
	if status != 0 && status != http.StatusOK {
		return response, InvalidStatusCode
	}
	return response, err
}

// DoNoDecodeWithStatus sends a request and returns the raw body and HTTP status.
// A complete non-200 response returns InvalidStatusCode and the received body,
// even when the body is not JSON. A body read failure returns the partial bytes
// and the read error. The status is zero when no response was received.
func (c *Client) DoNoDecodeWithStatus(method string, endpoint string, data interface{}) (response []byte, status int, err error) {
	response, status, _, err = c.doNoDecode(method, endpoint, data, false)
	return response, status, err
}

// DoNoDecodeWithHeaders sends a request and returns its raw body, HTTP status,
// and a copy of the response headers. It has the same error and redirect
// behavior as DoNoDecodeWithStatus. Headers are nil when no response was received.
func (c *Client) DoNoDecodeWithHeaders(method string, endpoint string, data interface{}) (response []byte, status int, headers http.Header, err error) {
	return c.doNoDecode(method, endpoint, data, true)
}

func requestQuery(endpoint *url.URL, data interface{}) url.Values {
	if data == nil {
		return endpoint.Query()
	}
	value := reflect.ValueOf(data)
	if value.Kind() == reflect.Ptr && value.IsNil() && value.Type().Elem().Kind() == reflect.Struct {
		// Optional query pointers remain nil when boxed in an interface.
		return endpoint.Query()
	}
	params := utils.StructToURLValues("http", data)
	if endpoint.RawQuery != "" {
		// Existing URL values precede tagged values with the same key.
		for key, values := range endpoint.Query() {
			params[key] = append(values, params[key]...)
		}
	}
	return params
}

func encodedRequestQuery(endpoint *url.URL, data interface{}, apiKey string) string {
	var params url.Values
	if data != nil || endpoint.RawQuery != "" {
		params = requestQuery(endpoint, data)
	}
	if len(params) == 0 {
		// These two fixed keys are already in url.Values.Encode order.
		return "api_key=" + url.QueryEscape(apiKey) + "&format=json"
	}
	params.Add("api_key", apiKey)
	params.Add("format", "json")
	return params.Encode()
}

func (c *Client) doNoDecode(method string, endpoint string, data interface{}, copyHeaders bool) (response []byte, status int, headers http.Header, err error) {
	var requestBody bytes.Buffer
	var contentType string
	if data != nil && method != http.MethodGet && method != http.MethodOptions {
		if contentType, err = c.constructBody(data, &requestBody); err != nil {
			return nil, 0, nil, err
		}
	}

	request, err := http.NewRequest(method, c.BaseURL+endpoint, &requestBody)
	if err != nil {
		return nil, 0, nil, err
	}

	request.Header.Set("Content-Type", contentType)
	request.URL.RawQuery = encodedRequestQuery(request.URL, data, c.APIKey)

	// b, err := httputil.DumpRequestOut(request, true)
	// if err != nil {
	// 	panic(err)
	// }
	// fmt.Println(string(b))

	resp, err := c.Client.Do(request)

	// b, err = httputil.DumpResponse(resp, true)
	// if err != nil {
	// 	panic(err)
	// }
	// fmt.Println(string(b))
	if err != nil {
		return nil, 0, nil, err
	}
	defer resp.Body.Close()
	if copyHeaders {
		headers = resp.Header.Clone()
	}
	response, err = ioutil.ReadAll(resp.Body)
	if err == nil && resp.StatusCode != http.StatusOK {
		return response, resp.StatusCode, headers, InvalidStatusCode
	}
	return response, resp.StatusCode, headers, err
}

// Do decodes a successful response into out and joins API error messages on
// failure. Use DoWithHTTPError to inspect the original non-200 response.
func (c *Client) Do(method string, endpoint string, data interface{}, out interface{}) error {
	read, err := c.DoNoDecode(method, endpoint, data)
	//Error handling is a bit weird
	if err != nil {
		return c.parseErrors(read, err)
	}
	if out == nil {
		return err
	}
	err = json.Unmarshal(read, out)
	return err
}

// DoWithHTTPError decodes a 200 response like Do. A complete non-200 response
// returns an *HTTPError, including for JSON error bodies. Use errors.As to
// access the status and raw body. Transport and body read errors pass through.
func (c *Client) DoWithHTTPError(method string, endpoint string, data interface{}, out interface{}) error {
	body, status, err := c.DoNoDecodeWithStatus(method, endpoint, data)
	if err == InvalidStatusCode && status != 0 && status != http.StatusOK {
		return &HTTPError{StatusCode: status, Body: body}
	}
	if err != nil || out == nil {
		return err
	}
	return json.Unmarshal(body, out)
}

func (c *Client) parseErrors(data []byte, err error) error {
	//Check if invalid status code - errors:[] response is returned only when statuscode is not 200
	if err == InvalidStatusCode {
		errs := &ErrorResponse{}
		//Try to parse to ErrorResponse
		unmerr := json.Unmarshal(data, errs)
		//Sometimes (status code: 500,404) errors:[] might not be returned, we return the err from the request when it happens
		if unmerr != nil || len(errs.Errors) == 0 {
			return err
		}
		//Join all errors in the ErrorResponse
		return errors.New(strings.Join(errs.Errors, ","))
	}
	return err
}
