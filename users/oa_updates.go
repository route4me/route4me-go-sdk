package users

import (
	"errors"
	"net/http"
	"net/url"
)

// OAUserUpdateFields contains the fields shared by OA account updates. Nil
// omits a field; non-nil pointers send its value, including false or "".
type OAUserUpdateFields struct {
	CompanyName *string `json:"company_name,omitempty"`
	FirstName   *string `json:"first_name,omitempty"`
	LastName    *string `json:"last_name,omitempty"`
	Website     *string `json:"website,omitempty"`
	PhoneNumber *string `json:"phone_number,omitempty"`
	IsActive    *bool   `json:"is_active,omitempty"`
}

// OAAffiliateUpdate contains the fields accepted by the affiliate PUT.
type OAAffiliateUpdate struct {
	OAUserUpdateFields
	Email    *string `json:"email,omitempty"`
	Password *string `json:"password,omitempty"`
}

// OAParticipantUpdate contains the fields accepted by the participant PUT.
type OAParticipantUpdate struct {
	OAUserUpdateFields
	AffiliateUserID *string `json:"affiliate_user_id,omitempty"`
}

// OAVendorUpdate contains the fields accepted by the telematics vendor PUT.
type OAVendorUpdate struct {
	OAUserUpdateFields
	VendorID *int64 `json:"vendor_id,omitempty"`
}

// OAAdminUpdate contains the administrator PUT fields. Nil omits a field.
type OAAdminUpdate struct {
	OAUserUpdateFields
	Password *string `json:"password,omitempty"`
}

// UpdateAdmin updates the supplied fields on an existing OA administrator.
func (s *OAService) UpdateAdmin(id string, fields *OAAdminUpdate) (*OAResponse, error) {
	if !validOAPathID(id) || fields == nil {
		return nil, errors.New("users: OA admin ID and update fields are required")
	}
	return s.writeOA(http.MethodPut, "/api/v1/user/admins/"+url.PathEscape(id), fields, "")
}

// SetVendorActive updates is_active for an OA telematics vendor. False
// deactivates the account and true activates it.
func (s *OAService) SetVendorActive(id string, active bool) (*OAResponse, error) {
	return s.setOAActive("vendors", id, active)
}

// RegisterParticipant submits an OA participant registration. It uses the
// registration endpoint and returns the original response without logging in.
func (s *OAService) RegisterParticipant(fields *OAParticipantParams) (*OAResponse, error) {
	if fields == nil {
		return nil, errors.New("users: OA participant registration fields are required")
	}
	return s.writeOA(http.MethodPost, "/api/v1/user/participants/register", fields, "")
}

func validOAPathID(id string) bool {
	return id != "" && id != "." && id != ".."
}

// UpdateAffiliate sends the supplied account fields to one OA affiliate.
func (s *OAService) UpdateAffiliate(id string, fields *OAAffiliateUpdate) (*OAResponse, error) {
	if !validOAPathID(id) || fields == nil {
		return nil, errors.New("users: OA affiliate ID and update fields are required")
	}
	return s.writeOA(http.MethodPut, "/api/v1/user/affiliates/"+url.PathEscape(id), fields, "")
}

// UpdateParticipant sends the supplied account fields to one OA participant.
func (s *OAService) UpdateParticipant(id string, fields *OAParticipantUpdate) (*OAResponse, error) {
	if !validOAPathID(id) || fields == nil {
		return nil, errors.New("users: OA participant ID and update fields are required")
	}
	return s.writeOA(http.MethodPut, "/api/v1/user/participants/"+url.PathEscape(id), fields, "")
}

// RenameParticipantConnection updates the name of a participant's telematics
// connection. The published PUT sends only the name in its JSON body.
func (s *OAService) RenameParticipantConnection(participantID, connectionID, name string) (*OAResponse, error) {
	path, err := participantConnectionPath(participantID, connectionID)
	if err != nil {
		return nil, err
	}
	fields := struct {
		Name string `json:"name"`
	}{name}
	return s.writeOA(http.MethodPut, path, fields, "")
}

func participantConnectionPath(participantID, connectionID string) (string, error) {
	if !validOAPathID(participantID) || !validOAPathID(connectionID) {
		return "", errors.New("users: OA participant and connection IDs are required")
	}
	return "/api/v1/user/participants/" + url.PathEscape(participantID) + "/telematics-connection/" + url.PathEscape(connectionID), nil
}

// UpdateVendor sends the supplied account fields to one OA telematics vendor.
func (s *OAService) UpdateVendor(id string, fields *OAVendorUpdate) (*OAResponse, error) {
	if !validOAPathID(id) || fields == nil {
		return nil, errors.New("users: OA vendor ID and update fields are required")
	}
	return s.writeOA(http.MethodPut, "/api/v1/user/vendors/"+url.PathEscape(id), fields, "")
}
