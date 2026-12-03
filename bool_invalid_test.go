package route4me

import "testing"

func TestUnmarshalJSONMalformedBoolean(t *testing.T) {
	for _, input := range []string{`"`, `"true`, `false"`, `2`, `unknown`} {
		t.Run(input, func(t *testing.T) {
			if _, err := UnmarshalJSON([]byte(input)); err == nil {
				t.Fatalf("UnmarshalJSON(%q) succeeded", input)
			}

			boolean := Bool(true)
			if err := boolean.UnmarshalJSON([]byte(input)); err == nil {
				t.Fatalf("Bool.UnmarshalJSON(%q) succeeded", input)
			}
			if !boolean {
				t.Fatal("invalid input changed Bool")
			}

			stringBoolean := StringBool(true)
			if err := stringBoolean.UnmarshalJSON([]byte(input)); err == nil {
				t.Fatalf("StringBool.UnmarshalJSON(%q) succeeded", input)
			}
			if !stringBoolean {
				t.Fatal("invalid input changed StringBool")
			}
		})
	}
}

func TestUnmarshalJSONAcceptedBooleanFormats(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  bool
	}{
		{`true`, true}, {`TRUE`, true}, {`1`, true}, {`"true"`, true}, {`"1"`, true},
		{`false`, false}, {`FALSE`, false}, {`0`, false}, {`"false"`, false}, {`"0"`, false},
		{`null`, false}, {`"null"`, false}, {``, false}, {`""`, false},
		{`"tRuE"`, true}, {`fAlSe`, false},
	} {
		t.Run(tc.input, func(t *testing.T) {
			got, err := UnmarshalJSON([]byte(tc.input))
			if err != nil || got != tc.want {
				t.Fatalf("UnmarshalJSON(%q) = %v, %v; want %v", tc.input, got, err, tc.want)
			}
		})
	}
}

func TestUnmarshalJSONBooleanErrorText(t *testing.T) {
	for _, value := range []string{"Null", "NULL", "FaLſE", " false ", "UnKnOwN"} {
		for _, input := range []string{value, `"` + value + `"`} {
			got, err := UnmarshalJSON([]byte(input))
			if got || err == nil || err.Error() != "Can't unmarshall unknown format to boolean "+value {
				t.Errorf("UnmarshalJSON(%q) = %v, %v", input, got, err)
			}
		}
	}
}
