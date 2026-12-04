package users

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"github.com/route4me/route4me-go-sdk/utils"
)

// OADeviceQuery selects an offset and time bounds for OA member-device data.
// Nil fields are omitted. The API interprets the bounds without SDK conversion.
type OADeviceQuery struct {
	Offset                     *int64 `http:"offset"`
	CreatedTimeFromTS          *int64 `http:"created_time_from_ts"`
	CreatedTimeTrimTS          *int64 `http:"created_time_trim_ts"`
	LastMovedAtFromTS          *int64 `http:"last_moved_at_from_ts"`
	LastMovedAtTrimTS          *int64 `http:"last_moved_at_trim_ts"`
	LastPositionReceivedFromTS *int64 `http:"last_position_received_from_ts"`
	LastPositionReceivedTrimTS *int64 `http:"last_position_received_trim_ts"`
}

func (q *OADeviceQuery) values() url.Values {
	if q == nil {
		return nil
	}
	return utils.StructToURLValues("http", q)
}

// OADeviceListQuery adds optional limit and search fields to a device list.
type OADeviceListQuery struct {
	OADeviceQuery
	Limit  *int64
	Search *string
}

func (q *OADeviceListQuery) values() url.Values {
	if q == nil {
		return url.Values{}
	}
	values := q.OADeviceQuery.values()
	if q.Limit != nil {
		values.Set("limit", strconv.FormatInt(*q.Limit, 10))
	}
	if q.Search != nil {
		values.Set("search", *q.Search)
	}
	return values
}

const oaMembersPath = "/api/v1/user/members"

// ListMemberDevices reads one list for the member named in the URL.
func (s *OAService) ListMemberDevices(memberID int64, query *OADeviceListQuery) (*OAResponse, error) {
	return s.oaAccountRequest(http.MethodGet, oaMembersPath+"/"+strconv.FormatInt(memberID, 10)+"/devices", query.values())
}

// ListAccountDevices reads one account-wide list. An optional member ID is a
// query filter on this endpoint. Nil leaves the filter absent.
func (s *OAService) ListAccountDevices(memberID *int64, query *OADeviceListQuery) (*OAResponse, error) {
	values := query.values()
	if memberID != nil {
		values.Set("member_id", strconv.FormatInt(*memberID, 10))
	}
	return s.oaAccountRequest(http.MethodGet, oaMembersPath+"/devices", values)
}

// GetMemberDevice reads one device's published data and metadata.
func (s *OAService) GetMemberDevice(deviceID string, query *OADeviceQuery) (*OAResponse, error) {
	return s.getMemberDeviceResource(deviceID, "", query.values())
}

// GetMemberDeviceTrack reads the device's track. The published response is a
// JSON array and is returned in the original response body.
func (s *OAService) GetMemberDeviceTrack(deviceID string) (*OAResponse, error) {
	return s.getMemberDeviceResource(deviceID, "/track", nil)
}

// GetMemberDeviceStop reads the stop identified by the API's timestamp string.
// The device ID and timestamp are escaped as independent path segments.
func (s *OAService) GetMemberDeviceStop(deviceID, timestamp string) (*OAResponse, error) {
	if !validOAPathID(timestamp) {
		return nil, errors.New("users: an OA stop timestamp is required")
	}
	return s.getMemberDeviceResource(deviceID, "/stops/"+url.PathEscape(timestamp), nil)
}

func (s *OAService) getMemberDeviceResource(id, suffix string, query url.Values) (*OAResponse, error) {
	if !validOAPathID(id) {
		return nil, errors.New("users: an OA device ID is required")
	}
	return s.oaAccountRequest(http.MethodGet, oaMembersPath+"/devices/"+url.PathEscape(id)+suffix, query)
}
