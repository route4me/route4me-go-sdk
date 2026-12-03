package tracking

import (
	"errors"
	"net/http"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

// V5BaseURL is the host prefix for the published API v5 tracking resources.
const V5BaseURL = "https://wh.route4me.com/modules"

// V5Service reads vehicle history and member history exports through its configured client.
type V5Service struct {
	Client *route4me.Client
}

// NewV5Service creates a tracking service with the published API v5 host and default timeout.
func NewV5Service(apiKey string) *V5Service {
	return NewV5ServiceWithOptions(apiKey, route4me.DefaultTimeout, V5BaseURL)
}

// NewV5ServiceWithOptions creates a history export service with a custom timeout
// and host prefix. Client.Client can be configured with a custom HTTP transport.
func NewV5ServiceWithOptions(apiKey string, timeout time.Duration, baseURL string) *V5Service {
	return &V5Service{Client: route4me.NewClientWithOptions(apiKey, timeout, baseURL)}
}

// ExportMemberHistory requests GET /api/v5.0/tracking-history/export with
// member_id and format=json. It reads the complete response into memory and
// returns the bytes unchanged, without decoding or validating the JSON export.
// The configured client's timeout and transport apply to the request.
//
// This implements the published member-only GET contract. It does not provide
// pagination, extra filters, POST file-format options or asynchronous job polling.
// HTTP 200 is successful under the shared client contract; other statuses return
// route4me.InvalidStatusCode and the received body. Read failures return partial
// bytes and the read error, and the response body is closed before returning.
func (service *V5Service) ExportMemberHistory(memberID int64) ([]byte, error) {
	if memberID <= 0 {
		return nil, errors.New("tracking: member ID must be positive")
	}
	query := &struct {
		MemberID int64 `http:"member_id"`
	}{MemberID: memberID}
	body, _, err := service.Client.DoNoDecodeWithStatus(http.MethodGet, "/api/v5.0/tracking-history/export", query)
	return body, err
}

// GetDeviceTrackingHistory retrieves the GPS history for a vehicle ID. It returns
// the response bytes as received. The published GET example requests JSON but
// does not specify a response schema for this endpoint.
func (service *V5Service) GetDeviceTrackingHistory(vehicleID string) ([]byte, error) {
	if vehicleID == "" {
		return nil, errors.New("tracking: vehicle ID is required")
	}
	query := &struct {
		VehicleID string `http:"vehicle_id"`
	}{VehicleID: vehicleID}
	body, _, err := service.Client.DoNoDecodeWithStatus(http.MethodGet, "/api/v5.0/gps", query)
	return body, err
}
