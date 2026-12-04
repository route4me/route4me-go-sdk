package tracking

import (
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/routing"
	"github.com/route4me/route4me-go-sdk/utils"
)

// RouteTrackingPoint contains the GPS fields for the POST tracking operation.
// Numeric zeros are transmitted, including positions on the equator or meridian.
type RouteTrackingPoint struct {
	MemberID   int64
	RouteID    string
	Course     float64
	Speed      float64
	Latitude   float64
	Longitude  float64
	DeviceType routing.DeviceType
	DeviceGUID string
}

// RouteTrackingPeriod selects a named period or a custom range in Unix seconds.
// Supply both dates for a custom range. Zero is a valid timestamp.
type RouteTrackingPeriod struct {
	Span      TimePeriod
	StartDate *int64
	EndDate   *int64
}

// CreateRouteTracking submits one GPS point in the query of a bodyless POST
// to /track/set.php. Use a client configured for https://api.route4me.com.
// A boolean status is required. A false status returns the acknowledgment
// and utils.ErrOperationFailed. SetGPS retains its separate GET contract.
func (s *Service) CreateRouteTracking(point *RouteTrackingPoint) (json.RawMessage, error) {
	if point == nil || point.RouteID == "" {
		return nil, errors.New("tracking: a route tracking point and route ID are required")
	}
	fields := url.Values{
		"frm":         {"JSON"},
		"member_id":   {strconv.FormatInt(point.MemberID, 10)},
		"route_id":    {point.RouteID},
		"device_type": {string(point.DeviceType)},
		"device_guid": {point.DeviceGUID},
	}
	for _, field := range []struct {
		name  string
		value float64
	}{
		{"course", point.Course}, {"speed", point.Speed}, {"lat", point.Latitude}, {"lng", point.Longitude},
	} {
		if math.IsNaN(field.value) || math.IsInf(field.value, 0) {
			return nil, errors.New("tracking: a GPS field must be a finite number")
		}
		fields.Set(field.name, strconv.FormatFloat(field.value, 'f', -1, 64))
	}
	body, err := s.routeTrackingRequest(http.MethodPost, setEndpoint, fields)
	if err != nil {
		return nil, err
	}
	var ack struct {
		Status *bool `json:"status"`
	}
	if err := json.Unmarshal(body, &ack); err != nil {
		return nil, err
	}
	if ack.Status == nil {
		return nil, errors.New("tracking: missing GPS status")
	}
	if !*ack.Status {
		return body, utils.ErrOperationFailed
	}
	return body, nil
}

// GetRouteTrackingHistory reads /get_device_location.php on the configured
// host (published host https://api.route4me.com). It returns the original JSON
// with all provider fields and numeric precision. Supply a named time period,
// or pass both bounds with an empty or custom span for a custom range.
func (s *Service) GetRouteTrackingHistory(routeID string, period RouteTrackingPeriod) (json.RawMessage, error) {
	if routeID == "" {
		return nil, errors.New("tracking: a route ID is required")
	}
	fields := url.Values{"route_id": {routeID}}
	switch period.Span {
	case "", TimePeriodCustom:
		if period.StartDate == nil || period.EndDate == nil {
			return nil, errors.New("tracking: both custom range bounds are required")
		}
		fields.Set("time_period", string(TimePeriodCustom))
		fields.Set("start_date", strconv.FormatInt(*period.StartDate, 10))
		fields.Set("end_date", strconv.FormatInt(*period.EndDate, 10))
	default:
		if period.StartDate != nil || period.EndDate != nil {
			return nil, errors.New("tracking: range bounds require a custom time period")
		}
		fields.Set("time_period", string(period.Span))
	}
	body, err := s.routeTrackingRequest(http.MethodGet, "/get_device_location.php", fields)
	if err != nil {
		return nil, err
	}
	if !json.Valid(body) {
		return nil, errors.New("tracking: invalid route history JSON")
	}
	return body, nil
}

// RouteTrackingHTTPError retains an unsuccessful response for inspection.
type RouteTrackingHTTPError struct {
	StatusCode int
	Body       []byte
}

func (e *RouteTrackingHTTPError) Error() string {
	return "tracking: HTTP status " + strconv.Itoa(e.StatusCode)
}

func (e *RouteTrackingHTTPError) Unwrap() error { return route4me.InvalidStatusCode }

type routeTrackingRequestError struct{ cause error }

func (e *routeTrackingRequestError) Error() string { return "tracking: route tracking request failed" }
func (e *routeTrackingRequestError) Unwrap() error { return e.cause }

func (s *Service) routeTrackingRequest(method, path string, fields url.Values) ([]byte, error) {
	request, err := http.NewRequest(method, s.Client.BaseURL+path, nil)
	if err != nil {
		return nil, &routeTrackingRequestError{cause: err}
	}
	fields.Set("api_key", s.Client.APIKey)
	request.URL.RawQuery = fields.Encode()
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", "application/json")
	configured := s.Client.Client
	client := http.Client{
		Transport:     configured.Transport,
		Jar:           configured.Jar,
		Timeout:       configured.Timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, &routeTrackingRequestError{cause: err}
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, &routeTrackingRequestError{cause: err}
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, &RouteTrackingHTTPError{StatusCode: response.StatusCode, Body: body}
	}
	return body, nil
}
