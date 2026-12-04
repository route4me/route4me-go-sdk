package geocoding

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
)

// GetStreetByID looks up a single rapid street record at /street_data/{pk}/.
// A JSON null response returns nil.
func (s *RapidService) GetStreetByID(pk int64) (*Address, error) {
	if pk <= 0 {
		return nil, errors.New("geocoding: a positive street ID is required")
	}
	var result *Address
	if err := s.client.Do(http.MethodGet, streetDataEndpoint+strconv.FormatInt(pk, 10)+"/", nil, &result); err != nil {
		return nil, err
	}
	return result, nil
}

// GetStreetsByZipcode retrieves the unpaginated /street_data/zipcode/{zipcode}/
// array, retaining the service's order and any leading zeros in the ZIP code.
func (s *RapidService) GetStreetsByZipcode(zipcode string) ([]Address, error) {
	if zipcode == "" || zipcode == "." || zipcode == ".." {
		return nil, errors.New("geocoding: a ZIP code is required")
	}
	var result []Address
	if err := s.client.Do(http.MethodGet, streetDataEndpoint+"zipcode/"+url.PathEscape(zipcode)+"/", nil, &result); err != nil {
		return nil, err
	}
	return result, nil
}
