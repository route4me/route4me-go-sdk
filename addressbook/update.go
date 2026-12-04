package addressbook

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/route4me/route4me-go-sdk"
)

// V5ContactFields preserves the JSON fields of a v5 address-book contact,
// including nested values and numbers without float64 conversion. An absent
// map key is omitted from a request; a present key sends its value, including
// an empty string, zero, false, empty array/object, or JSON null. A nil value
// also encodes as null. The API determines which fields accept null or clearing.
type V5ContactFields map[string]json.RawMessage

// contactUpdateBody adapts the JSON object to the client's struct-based query
// and form inspection without adding an envelope or query parameters.
type contactUpdateBody struct {
	Fields V5ContactFields
}

func (body *contactUpdateBody) MarshalJSON() ([]byte, error) {
	return json.Marshal(body.Fields)
}

// UpdateByID updates one contact at PUT /api/v5.0/address-book/addresses/{id}.
// The ID is sent in the path. Supply writable fields only; do not copy response
// metadata such as address_id or member_id into the request. The published
// schema requires address_1, cached_lat and cached_lng, alongside the fields to
// update. Fields are transmitted as supplied, without inventing default values.
// The response is the contact object, with all returned fields preserved.
// This method leaves the legacy Service.Update and Contact model unchanged.
func (s *V5Service) UpdateByID(id int64, fields V5ContactFields) (V5ContactFields, error) {
	if len(fields) == 0 {
		return nil, errors.New("addressbook: contact fields are required")
	}
	path := v5AddressesEndpoint + "/" + strconv.FormatInt(id, 10)
	body, status, err := s.Client.DoNoDecodeWithStatus(http.MethodPut, path, &contactUpdateBody{Fields: fields})
	if err != nil && err != route4me.InvalidStatusCode {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, &HTTPError{StatusCode: status, Body: body}
	}
	var response V5ContactFields
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, err
	}
	if response == nil {
		return nil, errors.New("addressbook: expected a contact object")
	}
	return response, nil
}
