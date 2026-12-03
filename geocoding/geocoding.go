package geocoding

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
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

// The geocoder returns confidence labels for matches and numeric confidence
// for some unsuccessful results. Preserve the original number text.
type confidenceText string

func (value *confidenceText) UnmarshalJSON(data []byte) error {
	if len(data) > 0 && (data[0] == '-' || (data[0] >= '0' && data[0] <= '9')) {
		*value = confidenceText(data)
		return nil
	}
	return json.Unmarshal(data, (*string)(value))
}

type geocodingResults []Geocoding

func (points *geocodingResults) UnmarshalJSON(data []byte) error {
	// Keep ordinary labels, nulls and partial results on the standard decoding path.
	err := json.Unmarshal(data, (*[]Geocoding)(points))
	field, ok := err.(*json.UnmarshalTypeError)
	if !ok || field.Value != "number" || (field.Field != "confidence" && !strings.HasSuffix(field.Field, ".confidence")) {
		return err
	}

	// Decode the mixed representation only when a numeric confidence was found.
	// Decoding the whole row also checks for independent errors in other fields.
	var rows []struct {
		Geocoding
		Confidence confidenceText `json:"confidence"`
	}
	err = json.Unmarshal(data, &rows)
	for i := range rows {
		(*points)[i].Confidence = string(rows[i].Confidence)
	}
	return err
}

func (s *Service) geocode(addresses string) ([]Geocoding, error) {
	points := geocodingResults{}
	err := s.Client.Do(http.MethodPost, geocoderEndpoint, &geocodeRequest{Addresses: addresses}, &points)
	return points, err
}

func (s *Service) ForwardAddress(address string) ([]Geocoding, error) {
	return s.geocode(address)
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
	return s.geocode(fmt.Sprintf("%f,%f", latitude, longitude))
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
