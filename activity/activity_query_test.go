package activity

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

func TestGetActivityTimeRange(t *testing.T) {
	tests := []struct {
		name  string
		query Query
		want  map[string]string
	}{
		{"unset", Query{}, map[string]string{}},
		{"start at epoch", Query{Start: time.Unix(0, 0)}, map[string]string{"start": "0"}},
		{"end only", Query{End: time.Unix(1495238400, 0)}, map[string]string{"end": "1495238400"}},
		{"range", Query{Start: time.Unix(100, 0), End: time.Unix(200, 0)}, map[string]string{"start": "100", "end": "200"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				query := r.URL.Query()
				for _, key := range []string{"start", "end"} {
					want, expected := tt.want[key]
					if values, present := query[key]; present != expected || (present && (len(values) != 1 || values[0] != want)) {
						t.Errorf("%s = %v, want %q (present %t)", key, values, want, expected)
					}
				}
				io.WriteString(w, `{"results":[{"activity_id":"a1"}]}`)
			}))
			defer server.Close()

			service := &Service{Client: route4me.NewClientWithOptions("test", time.Second, server.URL)}
			items, err := service.Get(&tt.query)
			if err != nil || len(items) != 1 || items[0].ID != "a1" {
				t.Fatalf("Get returned %v, %v", items, err)
			}
		})
	}
}
