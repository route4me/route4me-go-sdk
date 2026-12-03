package telematics

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

const (
	TelematicsBaseURL = "https://telematics.route4me.com"
	vendorsEndpoint   = "/api/vendors.php"
)

type TelematicsService struct {
	client *route4me.Client
}

func NewTelematicsService(APIKey string) *TelematicsService {
	return &TelematicsService{
		client: route4me.NewClientWithOptions(APIKey, route4me.DefaultTimeout, TelematicsBaseURL),
	}
}

func NewTelematicsServiceWithOptions(APIKey string, timeout time.Duration, baseURL string) *TelematicsService {
	return &TelematicsService{
		client: route4me.NewClientWithOptions(APIKey, timeout, baseURL),
	}
}

type getVendorsResponse struct {
	Vendors []Vendor `json:"vendors"`
}

func (s *TelematicsService) GetVendors() ([]Vendor, error) {
	response := &getVendorsResponse{}
	err := s.client.Do(http.MethodGet, vendorsEndpoint, nil, response)
	return response.Vendors, err
}

type getVendorRequest struct {
	VendorID int `http:"vendor_id"`
}

type getVendorResponse struct {
	Vendor *Vendor `json:"vendor"`
}

func (s *TelematicsService) GetVendor(vendor int) (*Vendor, error) {
	response := &getVendorResponse{}
	err := s.client.Do(http.MethodGet, vendorsEndpoint, &getVendorRequest{VendorID: vendor}, response)
	return response.Vendor, err
}

func (s *TelematicsService) SearchVendors(query *VendorQuery) ([]Vendor, error) {
	if query == nil {
		return s.GetVendors()
	}
	response := &getVendorsResponse{}
	err := s.client.Do(http.MethodGet, vendorsEndpoint, query, response)
	return response.Vendors, err
}

type compareVendorsRequest struct {
	Vendors   []int  `json:"vendors"`
	VendorIDs string `http:"vendors" json:"-"`
}

func (s *TelematicsService) CompareVendors(vendors ...int) ([]Vendor, error) {
	ids := make([]string, len(vendors))
	for i, vendor := range vendors {
		ids[i] = strconv.Itoa(vendor)
	}
	request := &compareVendorsRequest{Vendors: vendors, VendorIDs: strings.Join(ids, ",")}
	response := &getVendorsResponse{}
	err := s.client.Do(http.MethodGet, vendorsEndpoint, request, response)
	return response.Vendors, err
}
