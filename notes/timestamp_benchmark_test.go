package notes_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/route4me/route4me-go-sdk/notes"
)

func TestV5NotesNumericTimestampCompatibility(t *testing.T) {
	for _, token := range []string{
		"0", "-0", "-123", "9007199254740993", "-0.00700", "12E+999", "8e-01",
		strings.Repeat("9", 4096), "false", "true", "{}", "[]",
	} {
		name := token
		if len(name) > 16 {
			name = "long-integer"
		}
		t.Run(name, func(t *testing.T) {
			old := "prior"
			note := notes.Note{AddedAt: &old}
			source := []byte(`{"ts_added": ` + token + " }")
			var previous json.Number
			wantErr := json.Unmarshal([]byte(token), &previous)
			err := json.Unmarshal(source, &note)
			if wantErr != nil {
				if err == nil || reflect.TypeOf(err) != reflect.TypeOf(wantErr) || err.Error() != wantErr.Error() || note.AddedAt != &old {
					t.Errorf("different rejection: got %v, want %v", err, wantErr)
				}
				return
			}
			if err != nil || note.AddedAt == nil || *note.AddedAt != previous.String() {
				t.Fatalf("timestamp changed: %v", err)
			}
			for i := range source {
				source[i] = 'x'
			}
			if *note.AddedAt != previous.String() {
				t.Fatal("timestamp aliases input")
			}
		})
	}
}

// Compare the public decoder across revisions using identical notes and counts.
func BenchmarkNoteNumericTimestamps(b *testing.B) {
	const row = `{"note_id":17,"contents":"sample","ts_added":-1.234500E+20}`
	for _, count := range []int{1, 512} {
		data := []byte("[" + strings.Repeat(row+",", count-1) + row + "]")
		b.Run(fmt.Sprintf("Notes%d", count), func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(data)))
			for i := 0; i < b.N; i++ {
				var result []notes.Note
				if err := json.Unmarshal(data, &result); err != nil || len(result) != count {
					b.Fatalf("note decode failed: %v", err)
				}
			}
		})
	}
}
