package geocoding

import (
	"net/http"
	"testing"
)

func TestRapidOfflineStreetLookups(t *testing.T) {
	service := &RapidService{client: offlineGeocodingClient(t, http.MethodGet, "/street_data/9007199254740993/", nil, "", `{"zipcode":"00601","street_name":"EXAMPLE STREET"}`)}
	street, err := service.GetStreetByID(9007199254740993)
	if err != nil || street == nil || street.ZipCode != "00601" || street.Name != "EXAMPLE STREET" {
		t.Fatalf("street = %v, %v", street, err)
	}
	service.client = offlineGeocodingClient(t, http.MethodGet, "/street_data/3/", nil, "", "null")
	if street, err := service.GetStreetByID(3); err != nil || street != nil {
		t.Fatalf("null street = %v, %v", street, err)
	}
	for _, tc := range []struct {
		payload string
		noRows  bool
		count   int
	}{
		{`[{"zipcode":"00601","street_name":"B"},{"zipcode":"00601","street_name":"A"}]`, false, 2},
		{"[]", false, 0}, {"null", true, 0},
	} {
		service.client = offlineGeocodingClient(t, http.MethodGet, "/street_data/zipcode/00601%2Ftest%20%3F%23/", nil, "", tc.payload)
		rows, err := service.GetStreetsByZipcode("00601/test ?#")
		if err != nil || (rows == nil) != tc.noRows || len(rows) != tc.count {
			t.Fatalf("street array = %v, %v", rows, err)
		}
		if tc.count == 2 && (rows[0].Name != "B" || rows[1].Name != "A") {
			t.Fatal("street order changed")
		}
	}
}

func TestRapidOfflineStreetLookupErrors(t *testing.T) {
	service := &RapidService{}
	for _, pk := range []int64{0, -2} {
		if _, err := service.GetStreetByID(pk); err == nil {
			t.Fatal("invalid street ID accepted")
		}
	}
	for _, zip := range []string{"", ".", ".."} {
		if _, err := service.GetStreetsByZipcode(zip); err == nil {
			t.Fatal("invalid ZIP accepted")
		}
	}
	service.client = offlineGeocodingClient(t, http.MethodGet, "/street_data/3/", nil, "", "[]")
	if row, err := service.GetStreetByID(3); err == nil || row != nil {
		t.Fatal("unexpected single-street response accepted")
	}
	service.client = offlineGeocodingClient(t, http.MethodGet, "/street_data/zipcode/00601/", nil, "", `{} trailing`)
	if rows, err := service.GetStreetsByZipcode("00601"); err == nil || rows != nil {
		t.Fatal("invalid ZIP response accepted")
	}
}
