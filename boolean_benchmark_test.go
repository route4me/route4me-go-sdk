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
				got, err = route4me.UnmarshalJSON(data)
			}
			b.StopTimer()
			if got != tc.want || (err != nil) != tc.wantErr {
				b.Fatalf("token %q decoded as %v with error %v", tc.token, got, err)
			}
		})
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
