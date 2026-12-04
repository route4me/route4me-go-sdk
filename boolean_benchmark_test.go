package route4me_test

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/users"
)

func BenchmarkBooleanToken(b *testing.B) {
	benchmarkBooleanToken(b, route4me.UnmarshalJSON)
}

func BenchmarkBooleanTokenExactSpellings(b *testing.B) {
	benchmarkBooleanToken(b, decodeCommonBooleanToken)
}

// The benchmark candidate handles frequent wire spellings directly and passes
// other input to the SDK, preserving its mixed-case and diagnostic behavior.
func decodeCommonBooleanToken(data []byte) (bool, error) {
	switch string(data) {
	case "true", "1", `"true"`, `"TRUE"`, `"1"`:
		return true, nil
	case "false", "0", "null", `"false"`, `"FALSE"`, `"0"`:
		return false, nil
	default:
		return route4me.UnmarshalJSON(data)
	}
}

func benchmarkBooleanToken(b *testing.B, decode func([]byte) (bool, error)) {
	for _, tc := range []struct {
		name    string
		token   string
		want    bool
		wantErr bool
	}{
		{"True", "true", true, false},
		{"False", "false", false, false},
		{"QuotedUpperFalse", `"FALSE"`, false, false},
		{"QuotedMixedTrue", `"tRuE"`, true, false},
		{"One", "1", true, false},
		{"QuotedZero", `"0"`, false, false},
		{"Null", "null", false, false},
		{"Malformed", `"FaLsX"`, false, true},
	} {
		b.Run(tc.name, func(b *testing.B) {
			data := []byte(tc.token)
			var got bool
			var err error
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				got, err = decode(data)
			}
			b.StopTimer()
			if got != tc.want || (err != nil) != tc.wantErr {
				b.Fatalf("token %q decoded as %v with error %v", tc.token, got, err)
			}
		})
	}
}

func TestBooleanTokenCandidateCompatibility(t *testing.T) {
	for _, word := range []string{"true", "false", "null"} {
		for mask := 0; mask < 1<<len(word); mask++ {
			mixed := []byte(word)
			for i := range mixed {
				if mask&(1<<i) != 0 {
					mixed[i] -= 'a' - 'A'
				}
			}
			checkBooleanTokenCandidate(t, mixed)
			checkBooleanTokenCandidate(t, []byte(strconv.Quote(string(mixed))))
		}
	}
	for _, token := range []string{"", "0", "1", `"0"`, `"1"`, `""`, `"true`, `false"`, "2", "FaLſE", " false ", "\xff"} {
		checkBooleanTokenCandidate(t, []byte(token))
	}
}

func checkBooleanTokenCandidate(t *testing.T, token []byte) {
	t.Helper()
	want, wantErr := route4me.UnmarshalJSON(token)
	got, err := decodeCommonBooleanToken(token)
	if got != want || (err == nil) != (wantErr == nil) || (err != nil && err.Error() != wantErr.Error()) {
		t.Fatalf("token %q: got (%t, %v), want (%t, %v)", token, got, err, want, wantErr)
	}
}

// Each member contains quoted and unquoted booleans in the actual SDK model.
// Build the synthetic list before timing and decode into a fresh slice each time.
func BenchmarkMemberListBooleanDecode(b *testing.B) {
	const member = `{"member_first_name":"Sample","READONLY_USER":"FALSE","HIDE_ROUTED_ADDRESSES":true,"SHOW_ALL_DRIVERS":"tRuE","HIDE_VISITED_ADDRESSES":0,"HIDE_NONFUTURE_ROUTES":null}`
	for _, count := range []int{1, 512} {
		b.Run("Members"+strconv.Itoa(count), func(b *testing.B) {
			data := []byte("[" + strings.Repeat(member+",", count-1) + member + "]")
			var members []users.Member
			b.ReportAllocs()
			b.SetBytes(int64(len(data)))
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				members = nil
				if err := json.Unmarshal(data, &members); err != nil {
					b.Fatal(err)
				}
			}
			b.StopTimer()
			if len(members) != count {
				b.Fatalf("decoded %d members, want %d", len(members), count)
			}
			last := members[count-1]
			if last.ReadOnly || !last.HideRouteAddresses || !last.ShowAllDrivers || last.HideVisitedAddresses || last.HideNonFutureRoutes {
				b.Fatal("incorrect member flags")
			}
		})
	}
}
