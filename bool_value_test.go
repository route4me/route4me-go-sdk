package route4me

import (
	"encoding/json"
	"testing"
)

func TestBooleanValueMarshalling(t *testing.T) {
	for _, value := range []bool{true, false} {
		boolean := Bool(value)
		stringBoolean := StringBool(value)
		boolJSON, stringJSON := "false", `"FALSE"`
		if value {
			boolJSON, stringJSON = "true", `"TRUE"`
		}
		for _, tc := range []struct {
			name  string
			value interface{}
			want  string
		}{
			{"bool", boolean, boolJSON},
			{"bool pointer", &boolean, boolJSON},
			{"string bool", stringBoolean, stringJSON},
			{"string bool pointer", &stringBoolean, stringJSON},
			{"struct", struct {
				Bool       Bool       `json:"bool"`
				StringBool StringBool `json:"string_bool"`
			}{boolean, stringBoolean}, `{"bool":` + boolJSON + `,"string_bool":` + stringJSON + `}`},
			{"map", map[string]StringBool{"value": stringBoolean}, `{"value":` + stringJSON + `}`},
			{"slice", []StringBool{stringBoolean}, `[` + stringJSON + `]`},
			{"nil bool", (*Bool)(nil), "null"},
			{"nil string bool", (*StringBool)(nil), "null"},
		} {
			t.Run(tc.name+"/"+boolJSON, func(t *testing.T) {
				got, err := json.Marshal(tc.value)
				if err != nil || string(got) != tc.want {
					t.Fatalf("json.Marshal = %s, %v; want %s", got, err, tc.want)
				}
			})
		}
	}
}
