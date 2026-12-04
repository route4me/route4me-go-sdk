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

// RouteBreakType is one of the trigger names in the route-breaks schema.
type RouteBreakType string

const (
	BreakAtApproximateTimeOfDay RouteBreakType = "approximate_time_of_day"
	BreakAfterElapsedTime       RouteBreakType = "certain_number_of_total_elapsed_time"
	BreakAfterTravelTime        RouteBreakType = "certain_number_of_travel_time"
	BreakAfterServiceTime       RouteBreakType = "certain_number_of_service_time"
	BreakAfterLocations         RouteBreakType = "certain_number_of_locations"
)

// RouteBreak preserves the duration and ordered integer parameters supplied by
// the caller. Zero and negative integers are not changed; the schema specifies
// no minimum, unit conversion or relationship between params and route counts.
type RouteBreak struct {
	Type     RouteBreakType `json:"type"`
	Duration int64          `json:"duration"`
	Params   []int64        `json:"params"`
}

// RouteBreaksRequest inserts breaks for the supplied route IDs. Array order and
// duplicates are preserved. Nil arrays are sent as empty arrays, as the schema
// requires arrays and does not specify a minimum length. ReplaceExistingBreaks
// is always sent, including false; no existing-break replacement is inferred.
type RouteBreaksRequest struct {
	RouteIDs              []string     `json:"route_id"`
	Breaks                []RouteBreak `json:"breaks"`
	ReplaceExistingBreaks bool         `json:"replace_existing_breaks"`
}

// RouteBreaksResult retains the acknowledgment and any additional JSON fields.
// Status distinguishes absent/null from false; callers inspect it instead of
// assuming that an HTTP success means breaks were inserted.
type RouteBreaksResult struct {
	Status *bool           `json:"status"`
	Raw    json.RawMessage `json:"-"`
}

// RouteBreaksHTTPError retains an unexpected HTTP response without rendering
// request URLs or response contents in its error message.
type RouteBreaksHTTPError struct {
	StatusCode int
	Body       []byte
}

func (err *RouteBreaksHTTPError) Error() string {
	return fmt.Sprintf("routing: route-breaks HTTP status %d", err.StatusCode)
}
func (err *RouteBreaksHTTPError) Unwrap() error { return route4me.InvalidStatusCode }

type routeBreaksRequestError struct{ cause error }

func (err *routeBreaksRequestError) Error() string {
	return "routing: route-breaks request failed"
}
func (err *routeBreaksRequestError) Unwrap() error { return err.cause }
func (err *routeBreaksRequestError) Timeout() bool {
	var timeout interface{ Timeout() bool }
	return errors.As(err.cause, &timeout) && timeout.Timeout()
}

// InsertRouteBreaks submits POST /api/v5.0/route-breaks using the existing v5 host.
// The published success response is HTTP 200 with a JSON status object. This
// method does not infer trigger amounts, fetch routes, retry or follow redirects.
// The Java single-trigger helpers repeat the amount once per route ID; callers
// can supply that exact params array without imposing it on other break requests.
func (s *V5Service) InsertRouteBreaks(input *RouteBreaksRequest) (*RouteBreaksResult, error) {
	if input == nil {
		return nil, errors.New("routing: a route-breaks request is required")
	}
	request := *input
	if request.RouteIDs == nil {
		request.RouteIDs = []string{}
	}
	request.Breaks = append([]RouteBreak{}, input.Breaks...)
	for i := range request.Breaks {
		switch request.Breaks[i].Type {
		case BreakAtApproximateTimeOfDay, BreakAfterElapsedTime, BreakAfterTravelTime, BreakAfterServiceTime, BreakAfterLocations:
		default:
			return nil, errors.New("routing: unsupported route-break type")
		}
		if request.Breaks[i].Params == nil {
			request.Breaks[i].Params = []int64{}
		}
	}
	payload, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodPost, s.Client.BaseURL+"/api/v5.0/route-breaks", bytes.NewReader(payload))
	if err != nil {
		return nil, &routeBreaksRequestError{cause: err}
	}
	req.GetBody = nil
	req.URL.RawQuery = "api_key=" + url.QueryEscape(s.Client.APIKey)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	client := *s.Client.Client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(req)
	if err != nil {
		return nil, &routeBreaksRequestError{cause: err}
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, &routeBreaksRequestError{cause: err}
	}
	if response.StatusCode != http.StatusOK {
		return nil, &RouteBreaksHTTPError{StatusCode: response.StatusCode, Body: body}
	}
	var result *RouteBreaksResult
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errors.New("routing: expected a route-breaks acknowledgment object")
	}
	result.Raw = body
	return result, nil
}
