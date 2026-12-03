package telematics

import (
	"encoding/json"
	"testing"
)

func TestCompareVendorsRequestJSON(t *testing.T) {
	for _, tc := range []struct {
		name string
		ids  []int
		want string
	}{
		{"nil", nil, `{"vendors":null}`},
		{"empty", []int{}, `{"vendors":[]}`},
		{"multiple", []int{17, 23, 17, -5, 0}, `{"vendors":[17,23,17,-5,0]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := json.Marshal(compareVendorsRequest{Vendors: tc.ids, VendorIDs: vendorIDsCSV(tc.ids)})
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tc.want {
				t.Errorf("vendor comparison JSON = %s, want %s", got, tc.want)
			}
		})
	}
}
