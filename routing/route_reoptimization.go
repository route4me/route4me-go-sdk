package routing

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"

	"github.com/route4me/route4me-go-sdk/utils"
)

// ReoptimizeRoute requests a new sequence and returns the updated route.
// A nil remaining flag uses the service default. True requests only remaining
// stops. False explicitly selects the whole route. Optional parameters are a
// JSON object, allowing the caller to preserve zero, false and empty values.
func (s *Service) ReoptimizeRoute(routeID string, remaining *bool, parameters json.RawMessage) (*Route, error) {
	if routeID == "" {
		return nil, errors.New("routing: a route ID is required for reoptimization")
	}
	if parameters != nil {
		trimmed := bytes.TrimSpace(parameters)
		if len(trimmed) == 0 || trimmed[0] != '{' || !json.Valid(trimmed) {
			return nil, errors.New("routing: reoptimization parameters must be a JSON object")
		}
	}
	request := struct {
		RouteID    string          `http:"route_id" json:"-"`
		Reoptimize bool            `http:"reoptimize" json:"-"`
		Remaining  *bool           `http:"remaining" json:"-"`
		Parameters json.RawMessage `json:"parameters,omitempty"`
	}{routeID, true, remaining, parameters}
	var route *Route
	if err := s.putRouteReoptimization(&request, &route); err != nil {
		return nil, err
	}
	if route == nil {
		return nil, errors.New("routing: expected a reoptimized route")
	}
	return route, nil
}

// OptimizeRouteByCriteria submits a single v4 update using the supplied
// criterion, such as Distance or TimeWithTraffic, and reads the status reply.
func (s *Service) OptimizeRouteByCriteria(routeID, criterion string) (bool, error) {
	if routeID == "" || criterion == "" {
		return false, errors.New("routing: a route ID and optimization criterion are required")
	}
	request := struct {
		RouteID  string `http:"route_id" json:"-"`
		Disable  string `json:"disable_optimization"`
		Optimize string `json:"optimize"`
	}{routeID, "0", criterion}
	var result struct {
		Status *bool `json:"status"`
	}
	if err := s.putRouteReoptimization(&request, &result); err != nil {
		return false, err
	}
	if result.Status == nil {
		return false, errors.New("routing: expected an optimization status")
	}
	if !*result.Status {
		return false, utils.ErrOperationFailed
	}
	return true, nil
}

func (s *Service) putRouteReoptimization(request, result interface{}) error {
	client := *s.Client
	httpClient := *client.Client
	httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	client.Client = &httpClient
	err := client.Do(http.MethodPut, routeEndpoint, request, result)
	var requestErr *url.Error
	if errors.As(err, &requestErr) {
		return requestErr.Err
	}
	return err
}
