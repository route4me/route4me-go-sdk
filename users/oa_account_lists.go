package users

import (
	"net/http"
	"net/url"
	"strconv"
)

// OAPage selects one page of plain participants or telematics connections.
// Nil fields are omitted and non-nil fields are sent verbatim, including zero.
// The response body retains the API's metadata for caller-controlled pagination.
type OAPage struct {
	Offset *int64
	Limit  *int64
}

func oaPageValues(offset, limit *int64) url.Values {
	if offset == nil && limit == nil {
		return nil
	}
	values := url.Values{}
	if offset != nil {
		values.Set("offset", strconv.FormatInt(*offset, 10))
	}
	if limit != nil {
		values.Set("limit", strconv.FormatInt(*limit, 10))
	}
	return values
}

func (page *OAPage) values() url.Values {
	if page == nil {
		return nil
	}
	return oaPageValues(page.Offset, page.Limit)
}

// ListAdmins reads one list of OA administrator accounts.
func (s *OAService) ListAdmins() (*OAResponse, error) {
	return s.oaAccountRequest(http.MethodGet, "/api/v1/user/admins", nil)
}

// ListActiveAdmins reads the active OA administrator accounts.
func (s *OAService) ListActiveAdmins() (*OAResponse, error) {
	return s.oaAccountRequest(http.MethodGet, "/api/v1/user/admins/active", nil)
}

// ListActiveAffiliates reads the active OA affiliate accounts.
func (s *OAService) ListActiveAffiliates() (*OAResponse, error) {
	return s.oaAccountRequest(http.MethodGet, "/api/v1/user/affiliates/active", nil)
}

// ListAffiliates reads one OA affiliate list. A nil limit omits the query parameter.
func (s *OAService) ListAffiliates(limit *int64) (*OAResponse, error) {
	return s.oaAccountRequest(http.MethodGet, "/api/v1/user/affiliates", oaPageValues(nil, limit))
}

// ListVendors reads one list of OA telematics vendor accounts.
func (s *OAService) ListVendors() (*OAResponse, error) {
	return s.oaAccountRequest(http.MethodGet, "/api/v1/user/vendors", nil)
}

// ListActiveVendors reads the active OA telematics vendor accounts.
func (s *OAService) ListActiveVendors() (*OAResponse, error) {
	return s.oaAccountRequest(http.MethodGet, "/api/v1/user/vendors/active", nil)
}

// ListInactiveParticipants reads the inactive OA participant accounts.
func (s *OAService) ListInactiveParticipants() (*OAResponse, error) {
	return s.oaAccountRequest(http.MethodGet, "/api/v1/user/participants/non-active", nil)
}

// ListPlainParticipants reads one page of the OA plain-participant list.
func (s *OAService) ListPlainParticipants(page *OAPage) (*OAResponse, error) {
	return s.oaAccountRequest(http.MethodGet, "/api/v1/user/participants/plain", page.values())
}

// ListTelematicsConnections reads one page of OA telematics connections.
func (s *OAService) ListTelematicsConnections(page *OAPage) (*OAResponse, error) {
	return s.oaAccountRequest(http.MethodGet, "/api/v1/user/telematics-connections", page.values())
}
