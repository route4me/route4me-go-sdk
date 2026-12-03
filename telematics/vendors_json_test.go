package telematics

import (
	"encoding/json"
	"testing"
)

func TestCompareVendorsRequestJSON(t *testing.T) {
	got, err := json.Marshal(compareVendorsRequest{Vendors: []int{17, 23}})
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != `{"vendors":[17,23]}` {
		t.Errorf("unexpected vendor comparison JSON: %s", got)
	}
}
