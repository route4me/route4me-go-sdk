package tracking

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"testing"
)

// previousUserLocationsBenchmark preserves the decoder before the singleton
// fast path. Both benchmark adapters use the same json.Unmarshal entry point.
type previousUserLocationsBenchmark []UserLocation

func (locations *previousUserLocationsBenchmark) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || data[0] != '{' {
		return json.Unmarshal(data, (*[]UserLocation)(locations))
	}
	var records map[string]UserLocation
	if err := json.Unmarshal(data, &records); err != nil {
		return err
	}
	keys := make([]string, 0, len(records))
	for key := range records {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	result := make([]UserLocation, 0, len(keys))
	for _, key := range keys {
		result = append(result, records[key])
	}
	*locations = result
	return nil
}

func userLocationBenchmarkFixture(b *testing.B, count int) ([]byte, []UserLocation) {
	b.Helper()
	records := make(map[string]UserLocation, count)
	expected := make([]UserLocation, 0, count)
	for i := 0; i < count; i++ {
		id := strconv.Itoa(i + 1)
		record := UserLocation{
			Member: LocationMember{ID: json.Number(id), FirstName: "Example", LastName: "Driver"},
			Tracking: UserPositions{{
				RouteID: "route-1", DeviceID: "device-1", Latitude: 40.75, Longitude: -73.99,
				ActivityTimestamp: json.Number("1700000000"),
			}},
			FromCache: true,
		}
		records[id] = record
		expected = append(expected, record)
	}
	sort.Slice(expected, func(i, j int) bool {
		return expected[i].Member.ID.String() < expected[j].Member.ID.String()
	})
	payload, err := json.Marshal(records)
	if err != nil {
		b.Fatal(err)
	}
	return payload, expected
}

// BenchmarkUserLocations compares keyed decoding only. Fixture generation and
// final validation are untimed; ordinary package tests only compile this source.
func BenchmarkUserLocations(b *testing.B) {
	decoders := []struct {
		name   string
		decode func([]byte) ([]UserLocation, error)
	}{
		{"PreviousDecoder", func(payload []byte) ([]UserLocation, error) {
			var result previousUserLocationsBenchmark
			err := json.Unmarshal(payload, &result)
			return []UserLocation(result), err
		}},
		{"CurrentDecoder", func(payload []byte) ([]UserLocation, error) {
			var result userLocations
			err := json.Unmarshal(payload, &result)
			return []UserLocation(result), err
		}},
	}
	for _, count := range []int{0, 1, 2, 16, 4096} {
		b.StopTimer()
		payload, expected := userLocationBenchmarkFixture(b, count)
		for _, decoder := range decoders {
			b.Run(fmt.Sprintf("Members%d/%s", count, decoder.name), func(b *testing.B) {
				b.StopTimer()
				var result []UserLocation
				var err error
				b.ReportAllocs()
				b.SetBytes(int64(len(payload)))
				b.ResetTimer()
				b.StartTimer()
				for i := 0; i < b.N; i++ {
					result, err = decoder.decode(payload)
					if err != nil {
						b.Fatal(err)
					}
				}
				b.StopTimer()
				if !reflect.DeepEqual(result, expected) {
					b.Fatal("decoded user locations changed")
				}
				b.ReportMetric(float64(len(payload)), "response-bytes/op")
				b.ReportMetric(float64(count), "members/op")
			})
		}
	}
}
