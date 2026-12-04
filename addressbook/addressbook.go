package addressbook

import (
	"net/http"
	"strconv"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/utils"
)

const endpoint = "/api.v4/address_book.php"

type Service struct {
	Client *route4me.Client
}

type getResponse struct {
	Results []Contact `json:"results"`
	Total   int       `json:"total"`
}

func (s *Service) Get(query *Query) ([]Contact, int, error) {
	resp := &getResponse{}
	err := s.Client.Do(http.MethodGet, endpoint, query, resp)
	return resp.Results, resp.Total, err
}

// GetByID retrieves one legacy v4 contact, or nil if the result contains no
// matching ID. A request or decoding failure returns an error.
func (s *Service) GetByID(id uint64) (*Contact, error) {
	value := strconv.FormatUint(id, 10)
	// The legacy API's list form returns a results envelope. Use the same
	// repeated-ID convention as the v4 .NET client for a one-contact lookup.
	contacts, _, err := s.Get(&Query{AddressID: value + "," + value})
	if err != nil {
		return nil, err
	}
	for i := range contacts {
		if contacts[i].ID == id {
			contact := contacts[i]
			return &contact, nil
		}
	}
	return nil, nil
}

func (s *Service) Add(data *Contact) (*Contact, error) {
	resp := &Contact{}
	err := s.Client.Do(http.MethodPost, endpoint, data, resp)
	return resp, err
}

func (s *Service) Update(data *Contact) (*Contact, error) {
	resp := &Contact{}
	return resp, s.Client.Do(http.MethodPut, endpoint, data, resp)
}

type deleteRequest struct {
	AddressIDs []string `json:"address_ids"`
}

func (s *Service) Delete(ids []string) (bool, error) {
	request := &deleteRequest{AddressIDs: ids}
	resp := &utils.StatusResponse{}
	err := s.Client.Do(http.MethodDelete, endpoint, request, resp)
	return resp.Status, err
}
