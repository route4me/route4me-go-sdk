package vehicles

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func previousBulkVehicleType(raw json.RawMessage) bool {
	if !json.Valid(raw) {
		return false
	}
	if bytes.TrimSpace(raw)[0] == '"' {
		return true
	}
	var number json.Number
	return json.Unmarshal(raw, &number) == nil && number != "" && !strings.ContainsAny(string(number), ".eE")
}

func TestV5VehiclesBulkTypeCompatibility(t *testing.T) {
	check := func(raw string) {
		t.Helper()
		data := json.RawMessage(raw)
		if got, want := validBulkVehicleType(data), previousBulkVehicleType(data); got != want {
			t.Fatalf("validBulkVehicleType(%q) = %t, want %t", raw, got, want)
		}
	}
	for _, value := range []string{
		"", "null", "true", "false", "[]", "{}", `[0]`, `{"v":1}`, `""`, `"7.0e-1"`,
		`"\u0000"`, `"\ud800"`, `"\x"`, "9007199254740993", "-9223372036854775809",
		strings.Repeat("9", 4096), "1.000", "-0.0e+1000", "+0", "0x10", "01", "-01", "0 1",
	} {
		check(value)
		check(" \t\r\n" + value + "\n\t ")
	}
	// Exercise every short combination of numeric punctuation, signs and
	// representative digits, including leading zeros and signed exponents.
	const alphabet = "019.eE+-"
	prefixes := []string{""}
	for length := 1; length <= 4; length++ {
		var next []string
		for _, prefix := range prefixes {
			for _, char := range alphabet {
				value := prefix + string(char)
				check(value)
				next = append(next, value)
			}
		}
		prefixes = next
	}
	for i := 0; i < 256; i++ {
		value := string([]byte{byte(i)})
		check(value + "1")
		check("1" + value)
		check(`"` + value + `"`)
	}
}

func BenchmarkBulkVehicleTypeValidation(b *testing.B) {
	for _, tc := range []struct {
		name, token string
	}{
		{"integer", "9"}, {"large-integer", "9007199254740993123456789"},
		{"string", `"van"`}, {"fraction", "-1.5"}, {"null", "null"}, {"malformed", "01"},
	} {
		raw := json.RawMessage(tc.token)
		want := previousBulkVehicleType(raw)
		for _, implementation := range []struct {
			name  string
			valid func(json.RawMessage) bool
		}{
			{"previous", previousBulkVehicleType}, {"current", validBulkVehicleType},
		} {
			b.Run(tc.name+"/"+implementation.name, func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					if implementation.valid(raw) != want {
						b.Fatal("unexpected validation result")
					}
				}
			})
		}
	}
}
