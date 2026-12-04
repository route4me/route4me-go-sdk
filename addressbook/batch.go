package addressbook

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
)

// BatchContactResult holds the returned contacts or a status acknowledgement.
// Status is nil unless the response includes an explicit status.
type BatchContactResult struct {
	Results []V5ContactFields `json:"results"`
	Status  *bool             `json:"status"`
}

// BatchCreate creates the supplied v5 contacts in one request. Each contact
// supplies its own address fields, including address_1, cached_lat and cached_lng.
func (s *V5Service) BatchCreate(contacts []V5ContactFields) (*BatchContactResult, error) {
	if len(contacts) == 0 {
		return nil, errors.New("addressbook: at least one contact is required")
	}
	for _, contact := range contacts {
		if len(contact) == 0 {
			return nil, errors.New("addressbook: contact fields are required")
		}
	}
	input := &struct {
		Data []V5ContactFields `json:"data"`
	}{Data: contacts}
	return s.batchContacts(http.MethodPost, "/batch-create", input)
}

// BatchUpdateByIDs applies the same fields to all supplied contact IDs in one
// request. Pass target IDs in ids. Their order and duplicates are preserved.
func (s *V5Service) BatchUpdateByIDs(ids []int64, fields V5ContactFields) (*BatchContactResult, error) {
	if len(ids) == 0 || len(fields) == 0 {
		return nil, errors.New("addressbook: contact IDs and update fields are required")
	}
	if _, exists := fields["address_ids"]; exists {
		return nil, errors.New("addressbook: supply address_ids in the ids argument")
	}
	update := make(V5ContactFields, len(fields)+1)
	for k, v := range fields {
		update[k] = v
	}
	idData, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	update["address_ids"] = idData
	return s.batchContacts(http.MethodPut, "/batch-update", &contactUpdateBody{Fields: update})
}

func (s *V5Service) batchContacts(method, suffix string, input interface{}) (*BatchContactResult, error) {
	body, err := s.contactRequest(method, v5AddressesEndpoint+suffix, input)
	if err != nil {
		return nil, err
	}
	result := &BatchContactResult{}
	data := bytes.TrimSpace(body)
	if len(data) > 0 && data[0] == '[' {
		if err := json.Unmarshal(body, &result.Results); err != nil {
			return nil, err
		}
	} else {
		if err := json.Unmarshal(body, result); err != nil {
			return nil, err
		}
		if result.Results == nil && result.Status == nil {
			return nil, errors.New("addressbook: expected batch results or status")
		}
	}
	return result, nil
}
