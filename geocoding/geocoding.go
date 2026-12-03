package geocoding

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

const (
	RapidBaseURL          = "https://rapid.route4me.com"
	streetDataEndpoint    = "/street_data/"
	geocoderEndpoint      = "/api/geocoder.php"
	bulkGeocodingEndpoint = "/actions/upload/json-geocode.php"
)

type Service struct {
	Client *route4me.Client
}

type geocodeRequest struct {
	Addresses string `http:"addresses" json:"-"`
}

func (s *Service) ForwardAddress(address string) ([]Geocoding, error) {
	geo := []Geocoding{}
	err := s.Client.Do(http.MethodPost, geocoderEndpoint, &geocodeRequest{Addresses: address}, &geo)
	return geo, err
}

type forwardBulkRequest struct {
	Rows []Row `json:"rows"`
}

// ForwardBulk sends the legacy rows-based JSON upload request.
//
// Deprecated: The Route4Me cURL reference marks this upload endpoint obsolete.
// The offline example documents existing SDK behavior, not provider availability.
func (s *Service) ForwardBulk(addresses []Row) (*BulkResponse, error) {
	resp := &BulkResponse{}
	return resp, s.Client.Do(http.MethodPost, bulkGeocodingEndpoint, &forwardBulkRequest{Rows: addresses}, resp)
}

func (s *Service) ReverseAddress(latitude float64, longitude float64) ([]Geocoding, error) {
	geo := []Geocoding{}
	err := s.Client.Do(http.MethodPost, geocoderEndpoint, &geocodeRequest{Addresses: fmt.Sprintf("%f,%f", latitude, longitude)}, &geo)
	return geo, err
}

type RapidService struct {
	client *route4me.Client
}

func NewRapidService(APIKey string) *RapidService {
	return &RapidService{
		client: route4me.NewClientWithOptions(APIKey, route4me.DefaultTimeout, RapidBaseURL),
	}
}

func NewRapidServiceWithOptions(APIKey string, timeout time.Duration, baseURL string) *RapidService {
	return &RapidService{
		client: route4me.NewClientWithOptions(APIKey, timeout, baseURL),
	}
}

func (s *RapidService) GetAddresses() ([]Address, error) {
	response := []Address{}
	err := s.client.Do(http.MethodGet, streetDataEndpoint, nil, &response)
	return response, err
}

func (s *RapidService) GetSingleAddress(pk int) (*Address, error) {
	response := &Address{}
	return response, s.client.Do(http.MethodGet, streetDataEndpoint+strconv.Itoa(pk), nil, response)
}

func (s *RapidService) GetLimitedAddresses(limit int, offset int) ([]Address, error) {
	response := []Address{}
	err := s.client.Do(http.MethodGet, fmt.Sprintf("%s%d/%d/", streetDataEndpoint, offset, limit), nil, &response)
	return response, err
}

func (s *RapidService) GetAddressesByZipcode(zipcode string) ([]Address, error) {
	response := []Address{}
	err := s.client.Do(http.MethodGet, streetDataEndpoint+"zipcode/"+zipcode, nil, &response)
	return response, err
}

func (s *RapidService) GetLimitedAddressesByZipcode(zipcode string, limit int, offset int) ([]Address, error) {
	response := []Address{}
	err := s.client.Do(http.MethodGet, fmt.Sprintf("%s%s/%s/%d/%d/", streetDataEndpoint, "zipcode", zipcode, offset, limit), nil, &response)
	return response, err
}

func (s *RapidService) GetAddressesByZipcodeAndHousenumber(zipcode string, housenumber int) ([]Address, error) {
	response := []Address{}
	err := s.client.Do(http.MethodGet, fmt.Sprintf("%s%s/%s/%d/", streetDataEndpoint, "service", zipcode, housenumber), nil, &response)
	return response, err
}

func (s *RapidService) GetLimitedAddressesByZipcodeAndHousenumber(zipcode string, housenumber int, limit int, offset int) ([]Address, error) {
	response := []Address{}
	err := s.client.Do(http.MethodGet, fmt.Sprintf("%s%s/%s/%d/%d/%d/", streetDataEndpoint, "service", zipcode, housenumber, offset, limit), nil, &response)
	return response, err
}
