package tracking

import (
	"reflect"
	"strconv"
	"testing"
)

func previousRouteMembers(locations []UserLocation, routeID string) []UserLocation {
	matches := make([]UserLocation, 0)
	for _, location := range locations {
		positions := positionsForRoute(location.Tracking, routeID)
		if len(positions) > 0 {
			location.Tracking = positions
			matches = append(matches, location)
		}
	}
	return matches
}

func TestRouteMemberFilter(t *testing.T) {
	if got := locationsForRoute(nil, "selected"); got == nil || len(got) != 0 {
		t.Fatal("a null response must return an empty slice")
	}
	// Every combination of excluded, partially matched and fully matched
	// members in a five-member response, including repeated member names.
	for mask := 0; mask < 243; mask++ {
		input := make([]UserLocation, 5)
		states := mask
		for i := range input {
			positions := UserPositions{{RouteID: "other", Latitude: float64(i)}}
			switch states % 3 {
			case 1:
				positions = append(positions, UserPosition{RouteID: "selected", Latitude: float64(i)})
			case 2:
				positions[0].RouteID = "selected"
			}
			states /= 3
			input[i] = UserLocation{Member: LocationMember{FirstName: strconv.Itoa(i % 2)}, Tracking: positions, FromCache: i%2 == 0}
		}
		want := previousRouteMembers(input, "selected")
		got := locationsForRoute(input, "selected")
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("member selection changed for distribution %d", mask)
		}
		switch {
		case len(got) == len(input):
			if &got[0] != &input[0] {
				t.Fatal("full match copied the owned member slice")
			}
		case len(got) != 0:
			if cap(got) != len(got) {
				t.Fatal("partial match retained excess member capacity")
			}
			got[0].Member.FirstName = "changed"
			for i := range input {
				if input[i].Member.FirstName == "changed" {
					t.Fatal("partial match retained the input member slice")
				}
			}
		}
	}
}

// Each filter receives a fresh shallow copy of the decoded member records.
// Both timings include the same copy into a preallocated slice. Positions
// are immutable inputs to positionsForRoute. No network or decoding is timed.
func BenchmarkRouteMemberFilter(b *testing.B) {
	for _, size := range []int{1, 16, 4096} {
		for _, pattern := range []string{"All", "None", "Alternating", "LastOnly"} {
			members := make([]UserLocation, size)
			for i := range members {
				route := "other"
				if pattern == "All" || (pattern == "Alternating" && i%2 == 0) || (pattern == "LastOnly" && i == size-1) {
					route = "selected"
				}
				members[i].Tracking = UserPositions{{RouteID: route, Latitude: float64(i)}}
			}
			want := previousRouteMembers(members, "selected")
			for _, impl := range []struct {
				name   string
				filter func([]UserLocation, string) []UserLocation
			}{{"Previous", previousRouteMembers}, {"Current", locationsForRoute}} {
				b.Run(strconv.Itoa(size)+"/"+pattern+"/"+impl.name, func(b *testing.B) {
					scratch := make([]UserLocation, size)
					var got []UserLocation
					b.ReportAllocs()
					b.ResetTimer()
					for i := 0; i < b.N; i++ {
						copy(scratch, members)
						got = impl.filter(scratch, "selected")
					}
					b.StopTimer()
					if !reflect.DeepEqual(got, want) {
						b.Fatal("filtered members changed")
					}
				})
			}
		}
	}
}
