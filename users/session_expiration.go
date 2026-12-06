package users

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
)

// ExpireSession sends a bodyless GET to the session-expiration action. The
// endpoint expects user_id, whereas ValidateSession uses member_id. Configure
// the client with https://api.route4me.com or a custom endpoint. A successful
// HTTP 200 returns the response bytes without assuming an acknowledgment shape.
// Other statuses return their body and InvalidStatusCode. Redirects are refused.
func (s *Service) ExpireSession(guid string, userID int64) ([]byte, error) {
	if guid == "" || userID <= 0 || s.Client.APIKey == "" {
		return nil, errors.New("users: session GUID, positive user ID and API key are required")
	}
	req, err := http.NewRequest(http.MethodGet, s.Client.BaseURL+"/datafeed/session/expire_session.php", nil)
	if err != nil {
		return nil, &legacyMemberTransportError{cause: err}
	}
	req.URL.RawQuery = url.Values{
		"api_key": {s.Client.APIKey}, "session_guid": {guid},
		"user_id": {strconv.FormatInt(userID, 10)}, "format": {"json"},
	}.Encode()
	return s.doMemberRequest(req)
}
