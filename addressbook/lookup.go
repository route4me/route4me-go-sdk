package addressbook

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/route4me/route4me-go-sdk"
)

// V5ContactsResult contains contacts returned by a lookup or filter, in response
// order. Fields retains any returned field names. Total is optional and keeps
// the exact JSON number; a missing or null total is nil, unlike an explicit 0.
// Empty results and fields arrays remain distinct from missing or null arrays.
type V5ContactsResult struct {
	Fields  []string          `json:"fields"`
	Results []V5ContactFields `json:"results"`
	Total   *json.Number      `json:"total"`
}

// contactRequest handles contact operations whose documented success is HTTP
// 200, retaining read/transport failures and the body of other HTTP responses.
func (s *V5Service) contactRequest(method, path string, input interface{}) ([]byte, error) {
	body, status, err := s.Client.DoNoDecodeWithStatus(method, path, input)
	if err != nil && err != route4me.InvalidStatusCode {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, &HTTPError{StatusCode: status, Body: body}
	}
	return body, nil
}

// GetByID retrieves one v5 contact by its numeric address_id query parameter.
// The ID is sent exactly, including zero, without float64 conversion. The
// response is the contact object, with all returned JSON fields preserved.
func (s *V5Service) GetByID(id int64) (V5ContactFields, error) {
	query := &struct {
		ID *int64 `http:"address_id"`
	}{ID: &id}
	body, err := s.contactRequest(http.MethodGet, v5AddressesEndpoint+"/show", query)
	if err != nil {
		return nil, err
	}
	return decodeV5Contact(body)
}

// GetByIDs retrieves v5 contacts with a POST to the same /addresses/show path.
// The address_ids body retains input order and duplicates; IDs are not changed
// or converted to floating point. Nil and empty slices send an empty array.
// The server determines which IDs are valid.
// Results retain response order, which need not match request order. This
// method returns one response with its total; it does not fetch further pages.
func (s *V5Service) GetByIDs(ids []int64) (*V5ContactsResult, error) {
	if ids == nil {
		ids = []int64{}
	}
	input := &struct {
		IDs []int64 `json:"address_ids"`
	}{IDs: ids}
	body, err := s.contactRequest(http.MethodPost, v5AddressesEndpoint+"/show", input)
	if err != nil {
		return nil, err
	}
	var result *V5ContactsResult
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errors.New("addressbook: expected a contact results object")
	}
	return result, nil
}

// GetDepots lists depot-eligible address book contacts in response order.
// Each contact retains its original JSON field values.
func (s *V5Service) GetDepots() ([]V5ContactFields, error) {
	body, err := s.contactRequest(http.MethodGet, v5AddressesEndpoint+"/depots", nil)
	if err != nil {
		return nil, err
	}
	var contacts []V5ContactFields
	if err := json.Unmarshal(body, &contacts); err != nil {
		return nil, err
	}
	return contacts, nil
}
