package addressbook

import (
	"errors"
	"net/http"
)

// AddForMember creates a legacy v4 contact for an explicitly selected member.
// It sends memberID in both the query and JSON body, including zero, without
// changing data. The contact uses the same JSON fields as Add. Configure
// Service.Client with https://api.route4me.com for the published API host.
func (s *Service) AddForMember(memberID uint64, data *Contact) (*Contact, error) {
	if data == nil {
		return nil, errors.New("addressbook: contact is required")
	}
	request := &struct {
		*Contact
		MemberID *uint64 `http:"member_id" json:"member_id"`
	}{Contact: data, MemberID: &memberID}
	var contact *Contact
	if err := s.Client.Do(http.MethodPost, endpoint, request, &contact); err != nil {
		return nil, err
	}
	if contact == nil {
		return nil, errors.New("addressbook: expected a contact object")
	}
	return contact, nil
}
