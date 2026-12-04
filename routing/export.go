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
)

// RouteExportOptions selects the file format and columns for ExportRoute.
// An empty Format defaults to csv. A nil AllCustomFields defaults to true;
// a pointer to false explicitly disables it. Nil Columns leaves column choice
// to the API; an empty non-nil slice sends []. Column order and duplicates are
// preserved, and no column names or formats are rewritten or filtered.
type RouteExportOptions struct {
	Format          string
	AllCustomFields *bool
	Columns         []string
}

// RouteExport is an undecoded export response. Body retains the exact file
// bytes, including non-JSON formats; Headers is an independent copy. Callers
// may inspect Content-Type and Content-Disposition without parsing the body.
type RouteExport struct {
	Body       []byte
	StatusCode int
	Headers    http.Header
}

// RouteExportHTTPError reports an unexpected HTTP status without exposing the
// response body. The returned RouteExport retains that body and its headers.
type RouteExportHTTPError struct{ StatusCode int }

func (err *RouteExportHTTPError) Error() string {
	return fmt.Sprintf("routing: export HTTP status %d", err.StatusCode)
}
func (err *RouteExportHTTPError) Unwrap() error { return route4me.InvalidStatusCode }

type routeExportRequestError struct{ cause error }

func (err *routeExportRequestError) Error() string { return "routing: export request failed" }
func (err *routeExportRequestError) Unwrap() error { return err.cause }
func (err *routeExportRequestError) Timeout() bool {
	var timeout interface{ Timeout() bool }
	return errors.As(err.cause, &timeout) && timeout.Timeout()
}

// ExportRoute posts JSON to /api/v5.0/route-export/{route_id}/export using the
// published Python v5 export contract. The configured API key is sent as a
// bearer token; no format or authentication query parameters are added.
// The configured HTTP client, transport, timeout and redirect policy are kept.
// A successful synchronous export has status 200 and is never JSON-decoded.
// Other statuses return a RouteExport and RouteExportHTTPError. A body read
// failure returns the partial RouteExport and the read error through Unwrap.
// The deprecated legacy action and the separate /routes/{id}/export API are
// different operations and are not used by this method.
func (s *V5Service) ExportRoute(routeID string, options *RouteExportOptions) (*RouteExport, error) {
	if routeID == "" || routeID == "." || routeID == ".." {
		return nil, errors.New("routing: export requires a non-empty route ID without dot segments")
	}
	data := struct {
		Format          string    `json:"format"`
		AllCustomFields bool      `json:"all_custom_fields"`
		Columns         *[]string `json:"columns,omitempty"`
	}{Format: "csv", AllCustomFields: true}
	if options != nil {
		if options.Format != "" {
			data.Format = options.Format
		}
		if options.AllCustomFields != nil {
			data.AllCustomFields = *options.AllCustomFields
		}
		if options.Columns != nil {
			data.Columns = &options.Columns
		}
	}
	var body bytes.Buffer
	if err := json.NewEncoder(&body).Encode(data); err != nil {
		return nil, &routeExportRequestError{cause: err}
	}
	request, err := http.NewRequest(http.MethodPost, s.Client.BaseURL+"/api/v5.0/route-export/"+url.PathEscape(routeID)+"/export", &body)
	if err != nil {
		return nil, &routeExportRequestError{cause: err}
	}
	request.Header.Set("Authorization", "Bearer "+s.Client.APIKey)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, */*;q=0.8")
	response, err := s.Client.Client.Do(request)
	if err != nil {
		return nil, &routeExportRequestError{cause: err}
	}
	defer response.Body.Close()
	result := &RouteExport{StatusCode: response.StatusCode, Headers: response.Header.Clone()}
	result.Body, err = io.ReadAll(response.Body)
	if err != nil {
		return result, &routeExportRequestError{cause: err}
	}
	if response.StatusCode != http.StatusOK {
		return result, &RouteExportHTTPError{StatusCode: response.StatusCode}
	}
	return result, nil
}
