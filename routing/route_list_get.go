package routing

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"

	"github.com/route4me/route4me-go-sdk"
)

// GetWebRoutes retrieves one page from GET /webapi/v5.0/routes, relative to
// the configured WH modules base. Limit and offset are always sent exactly,
// including zero; no default is inferred and no later page is requested.
// The result retains route order, complete rows, links, metadata and raw JSON.
// This is the cURL web API read, separate from the POST GetRoutes/GetRoutesList
// operations. It sends no body or format query and does not follow redirects.
func (s *V5Service) GetWebRoutes(limit, offset uint64) (*RouteListPage, error) {
	request, err := http.NewRequest(http.MethodGet, s.Client.BaseURL+"/webapi/v5.0/routes", nil)
	if err != nil {
		return nil, &webRouteListRequestError{cause: err}
	}
	request.URL.RawQuery = "api_key=" + url.QueryEscape(s.Client.APIKey) + "&limit=" + strconv.FormatUint(limit, 10) + "&offset=" + strconv.FormatUint(offset, 10)
	client := *s.Client.Client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(request)
	if err != nil {
		return nil, &webRouteListRequestError{cause: err}
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, &webRouteListRequestError{cause: err}
	}
	if response.StatusCode != http.StatusOK {
		return nil, &WebRouteListHTTPError{StatusCode: response.StatusCode, Body: body, Header: response.Header.Clone()}
	}
	result, err := decodeRouteListPage(body)
	if err != nil {
		return nil, &webRouteListRequestError{cause: err}
	}
	return result, nil
}

// WebRouteListHTTPError retains an unsuccessful GET route-list response.
// Error text excludes the credential-bearing URL and response values.
type WebRouteListHTTPError struct {
	StatusCode int
	Body       []byte
	Header     http.Header
}

func (err *WebRouteListHTTPError) Error() string {
	return fmt.Sprintf("routing: web route-list HTTP status %d", err.StatusCode)
}
func (err *WebRouteListHTTPError) Unwrap() error { return route4me.InvalidStatusCode }

type webRouteListRequestError struct{ cause error }

func (err *webRouteListRequestError) Error() string { return "routing: web route-list request failed" }
func (err *webRouteListRequestError) Unwrap() error { return err.cause }
func (err *webRouteListRequestError) Timeout() bool {
	var timeout interface{ Timeout() bool }
	return errors.As(err.cause, &timeout) && timeout.Timeout()
}
