package routing

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/route4me/route4me-go-sdk"
)

// AddOrdersToRouteQuery identifies the route and optionally requests the API's
// numeric redirect flag. Nil omits redirect; pointers preserve explicit 0 or 1.
// The SDK returns redirects to the caller instead of following them.
type AddOrdersToRouteQuery struct {
	RouteID  string `http:"route_id" json:"-"`
	Redirect *int   `http:"redirect" json:"-"`
}

// AddOrdersToRouteHTTPError preserves an unexpected response, including redirect
// headers and body, without placing response contents in its error message.
type AddOrdersToRouteHTTPError struct {
	StatusCode int
	Header     http.Header
	Body       []byte
}

func (err *AddOrdersToRouteHTTPError) Error() string {
	return fmt.Sprintf("routing: add orders HTTP status %d", err.StatusCode)
}

func (err *AddOrdersToRouteHTTPError) Unwrap() error { return route4me.InvalidStatusCode }

type addOrdersRequestError struct{ cause error }

func (err *addOrdersRequestError) Error() string { return "routing: add orders request failed" }
func (err *addOrdersRequestError) Unwrap() error { return err.cause }

type routeOrderAddress struct {
	Address
	Latitude  float64 `json:"lat"`
	Longitude float64 `json:"lng"`
}

// AddOrdersToRoute sends one PUT /api.v4/route.php and returns the updated Route.
// Addresses reuse Address, including order_id and metadata. Coordinates are
// always sent, including zero; other fields retain Address's omission behavior,
// so depot/other entries without an order ID do not acquire one.
// Nil parameters omit the optional body member. A non-nil JSON object preserves
// explicit false, zero and empty options; callers can also marshal RouteParameters
// when its standard omitempty behavior is desired. An empty object stays present.
// Query fields are excluded from the JSON body. The configured host, transport
// and timeout are retained, while redirects are refused on a private client copy
// so the update is not replayed or replaced by an implicit follow-up request.
func (s *Service) AddOrdersToRoute(query *AddOrdersToRouteQuery, addresses []Address, parameters json.RawMessage) (*Route, error) {
	if query == nil || query.RouteID == "" || len(addresses) == 0 {
		return nil, errors.New("routing: a route ID and addresses are required")
	}
	if parameters != nil {
		var object map[string]json.RawMessage
		if json.Unmarshal(parameters, &object) != nil || object == nil {
			return nil, errors.New("routing: route parameters must be a JSON object or nil")
		}
	}
	items := make([]routeOrderAddress, len(addresses))
	for i, address := range addresses {
		items[i] = routeOrderAddress{Address: address, Latitude: address.Latitude, Longitude: address.Longitude}
	}
	request := struct {
		RouteID    string              `http:"route_id" json:"-"`
		Redirect   *int                `http:"redirect" json:"-"`
		Addresses  []routeOrderAddress `json:"addresses"`
		Parameters json.RawMessage     `json:"parameters,omitempty"`
	}{query.RouteID, query.Redirect, items, parameters}
	client := *s.Client
	httpClient := *client.Client
	httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	client.Client = &httpClient
	body, status, headers, err := client.DoNoDecodeWithHeaders(http.MethodPut, routeEndpoint, &request)
	if err != nil && err != route4me.InvalidStatusCode {
		return nil, &addOrdersRequestError{cause: err}
	}
	if status != http.StatusOK {
		return nil, &AddOrdersToRouteHTTPError{StatusCode: status, Header: headers, Body: body}
	}
	var result *Route
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errors.New("routing: expected an updated route")
	}
	return result, nil
}
