package routing

import (
	"encoding/json"
	"testing"
)

func TestOptimizationParametersAddressesJSON(t *testing.T) {
	tests := []struct {
		name      string
		addresses []*Address
	}{
		{"nil", nil},
		{"empty", []*Address{}},
		{"populated", []*Address{{AddressString: "Depot"}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			data, err := json.Marshal(OptimizationParameters{Addresses: tc.addresses})
			if err != nil {
				t.Fatal(err)
			}
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(data, &fields); err != nil {
				t.Fatal(err)
			}
			addresses, present := fields["addresses"]
			if len(tc.addresses) == 0 {
				if present {
					t.Errorf("expected addresses to be omitted, got %s", addresses)
				}
				return
			}
			var got []Address
			if err := json.Unmarshal(addresses, &got); err != nil {
				t.Fatal(err)
			}
			if len(got) != 1 || got[0].AddressString != "Depot" {
				t.Errorf("unexpected addresses: %s", addresses)
			}
		})
	}
}
