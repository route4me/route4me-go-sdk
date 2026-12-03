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
	request := &compareVendorsRequest{Vendors: vendors, VendorIDs: vendorIDsCSV(vendors)}
	response := &getVendorsResponse{}
	err := s.client.Do(http.MethodGet, vendorsEndpoint, request, response)
	return response.Vendors, err
}

func vendorIDsCSV(vendors []int) string {
	switch len(vendors) {
	case 0:
		return ""
	case 1:
		return strconv.Itoa(vendors[0])
	}
	var ids strings.Builder
	var digits [20]byte // Enough for a signed 64-bit integer, including its sign.
	for i, vendor := range vendors {
		if i != 0 {
			ids.WriteByte(',')
		}
		ids.Write(strconv.AppendInt(digits[:0], int64(vendor), 10))
	}
	return ids.String()
}
