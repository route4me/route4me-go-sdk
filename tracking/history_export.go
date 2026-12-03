package tracking

import (
	"errors"
	"net/http"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

// V5BaseURL is the host prefix used by the published member-history export.
const V5BaseURL = "https://wh.route4me.com/modules"

// V5Service uses its configured client for the legacy API v5 history export.
type V5Service struct {
	Client *route4me.Client
}

// NewV5Service creates a history export service with the published host and the
// shared client's default timeout.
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
