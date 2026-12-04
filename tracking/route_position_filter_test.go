package tracking

import (
	"reflect"
	"strconv"
	"testing"
)

func copyMatchingPositions(positions UserPositions, routeID string) UserPositions {
	var matches UserPositions
	for _, position := range positions {
		if position.RouteID == routeID {
			matches = append(matches, position)
		}
	}
	return matches
}

func TestRoutePositionFilter(t *testing.T) {
	// Try every match distribution up to eight positions, including duplicate
	// device IDs. Nonmatching devices keep distinct fields to expose reordering.
	for size := 0; size <= 8; size++ {
		for mask := 0; mask < 1<<size; mask++ {
			input := make(UserPositions, size)
			for i := range input {
				input[i] = UserPosition{RouteID: "other", DeviceID: strconv.Itoa(i % 3), Latitude: float64(i)}
				if mask&(1<<i) != 0 {
					input[i].RouteID = "selected"
				}
			}
			want := copyMatchingPositions(input, "selected")
			got := positionsForRoute(input, "selected")
			if len(got) != len(want) || (len(got) > 0 && !reflect.DeepEqual(got, want)) {
				t.Fatalf("size %d, mask %d: got %+v, want %+v", size, mask, got, want)
			}
			if len(got) > 0 && len(got) < len(input) {
				got[0].DeviceID = "changed"
				for _, position := range input {
					if position.DeviceID == "changed" {
						t.Fatal("partial result retained the original position slice")
					}
				}
			}
		}
	}
}

func BenchmarkRoutePositionFilter(b *testing.B) {
	for _, size := range []int{0, 1, 16, 4096} {
		for _, pattern := range []string{"All", "None", "Alternating", "OnlyLast"} {
			positions := make(UserPositions, size)
			for i := range positions {
				if pattern == "All" || (pattern == "Alternating" && i%2 == 0) || (pattern == "OnlyLast" && i == size-1) {
					positions[i].RouteID = "selected"
				}
			}
			want := copyMatchingPositions(positions, "selected")
			for _, impl := range []struct {
				name   string
				filter func(UserPositions, string) UserPositions
			}{{"Previous", copyMatchingPositions}, {"Current", positionsForRoute}} {
				b.Run(strconv.Itoa(size)+"/"+pattern+"/"+impl.name, func(b *testing.B) {
					var got UserPositions
					b.ReportAllocs()
					for i := 0; i < b.N; i++ {
						got = impl.filter(positions, "selected")
					}
					b.StopTimer()
					if len(got) != len(want) || (len(got) > 0 && !reflect.DeepEqual(got, want)) {
						b.Fatal("filtered positions changed")
					}
				})
			}
		}
	}
}
