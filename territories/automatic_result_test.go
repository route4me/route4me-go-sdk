package territories_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/route4me/route4me-go-sdk/territories"
)

func TestAutomaticTerritoriesResultJSONCompatibility(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
	}{
		{"object", `{"clusters":[{"id":9007199254740993,"value":1e9999}]}`},
		{"array", `[ {"id":1}, null, "value" ]`},
		{"duplicate keys", `{"id":1,"id":2}`},
		{"null", `null`},
		{"true", `true`},
		{"false", `false`},
		{"number", `-1.25e3`},
		{"string", `"value"`},
		{"empty string", `""`},
		{"escaped string", `"\u0000\ud800"`},
		{"invalid UTF-8 in string", string([]byte{'"', 0xff, '"'})},
		{"leading whitespace", " \t\r\n{\"clusters\":[]}"},
		{"trailing whitespace", "{\"clusters\":[]} \t\r\n"},
		{"large padding", strings.Repeat(" ", 8192) + "null" + strings.Repeat("\n", 8192)},
		{"empty", ""},
		{"whitespace only", " \t\r\n"},
		{"incomplete", `{"clusters":[`},
		{"extra value", `{} []`},
		{"trailing garbage", `null!`},
		{"leading garbage", `!null`},
		{"non-JSON whitespace", "\u00a0null"},
		{"vertical tab", "null\v"},
		{"form feed", "\fnull"},
		{"byte order mark", "\ufeffnull"},
		{"nesting limit", strings.Repeat("[", 10001) + "0" + strings.Repeat("]", 10001)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var want json.RawMessage
			wantErr := json.Unmarshal([]byte(tc.body), &want)
			service := automaticExample(http.MethodGet, "/job-tracker/result/job-1", "", http.StatusOK, nil, tc.body)
			got, err := service.GetAutomaticTerritoriesJobResult("job-1")
			if !bytes.Equal(got, want) || (got == nil) != (want == nil) {
				t.Fatal("result bytes differ from the original RawMessage decoding")
			}
			if wantErr == nil {
				if err != nil {
					t.Fatalf("valid JSON returned %v", err)
				}
				return
			}
			var gotSyntax, wantSyntax *json.SyntaxError
			if !errors.As(err, &gotSyntax) || !errors.As(wantErr, &wantSyntax) ||
				err.Error() != wantErr.Error() || gotSyntax.Offset != wantSyntax.Offset {
				t.Fatalf("JSON error = %v, want %v with matching syntax offset", err, wantErr)
			}
		})
	}
}

type automaticResultBody struct {
	io.Reader
	closed bool
}

func (body *automaticResultBody) Close() error {
	body.closed = true
	return nil
}

func TestAutomaticTerritoriesResultOwnership(t *testing.T) {
	payload := []byte(`{"clusters":[]}`)
	service := automaticExample(http.MethodGet, "/job-tracker/result/job-1", "", http.StatusOK, nil, string(payload))
	fixtureTransport := service.Client.Client.Transport
	var bodies []*automaticResultBody
	service.Client.Client.Transport = exampleTransport(func(request *http.Request) (*http.Response, error) {
		response, err := fixtureTransport.RoundTrip(request)
		if err != nil {
			return nil, err
		}
		response.Body.Close()
		body := &automaticResultBody{Reader: bytes.NewReader(payload)}
		bodies = append(bodies, body)
		response.Body = body
		return response, nil
	})
	first, err := service.GetAutomaticTerritoriesJobResult("job-1")
	if err != nil {
		t.Fatal(err)
	}
	second, err := service.GetAutomaticTerritoriesJobResult("job-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(bodies) != 2 || !bodies[0].closed || !bodies[1].closed {
		t.Fatal("response bodies were not closed before returning")
	}
	if !bytes.Equal(first, payload) || !bytes.Equal(second, payload) {
		t.Fatal("response bytes changed")
	}
	if cap(first) != len(first) || cap(second) != len(second) {
		t.Fatal("compact result exposes spare response-buffer capacity")
	}
	first[0] = '['
	if second[0] != '{' || payload[0] != '{' {
		t.Fatal("a caller mutation changed another result or the transport fixture")
	}
	payload[0] = '!'
	if first[0] != '[' || second[0] != '{' {
		t.Fatal("transport storage is shared with a returned result")
	}
	extended := append(second, '!')
	extended[0] = '['
	if second[0] != '{' {
		t.Fatal("appending reused the returned result's backing storage")
	}
}

func TestAutomaticTerritoriesResultWithHeaders(t *testing.T) {
	headers := http.Header{"X-Job-Id": {"job-1"}, "X-Extra": {"one", "two"}, "Location": {"/unrelated"}}
	want := headers.Clone()
	for _, tc := range []struct {
		status int
		body   string
	}{
		{http.StatusOK, `{"clusters":[]}`},
		{http.StatusConflict, "still processing"},
	} {
		service := automaticExample(http.MethodGet, "/job-tracker/result/job-1", "", tc.status, headers, tc.body)
		result, err := service.GetAutomaticTerritoriesJobResult("job-1")
		if tc.status == http.StatusOK {
			if err != nil || string(result) != tc.body {
				t.Fatalf("result = %s, %v", result, err)
			}
		} else {
			var httpErr *territories.AutomaticTerritoriesHTTPError
			if result != nil || !errors.As(err, &httpErr) || httpErr.StatusCode != tc.status || string(httpErr.Body) != tc.body {
				t.Fatalf("unexpected error response: %s, %v", result, err)
			}
		}
		if !reflect.DeepEqual(headers, want) {
			t.Fatal("result lookup changed transport-owned headers")
		}
	}
}

// Use the same payload and transport to compare the full public result call
// across revisions. Only the number of response header entries changes.
func BenchmarkAutomaticTerritoriesResultHeaders(b *testing.B) {
	const payload = `{"clusters":[{"id":9007199254740993}]}`
	for _, count := range []int{0, 8, 64} {
		b.Run("Headers"+strconv.Itoa(count), func(b *testing.B) {
			headers := make(http.Header, count)
			for i := 0; i < count; i++ {
				headers["X-Example-"+strconv.Itoa(i)] = []string{"first", "second"}
			}
			service := territories.NewV5ServiceWithOptions("example-key", 0, "https://example.invalid")
			service.Client.Client.Transport = exampleTransport(func(r *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: http.StatusOK, Header: headers, Body: io.NopCloser(strings.NewReader(payload)), Request: r}, nil
			})
			var result json.RawMessage
			var err error
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				result, err = service.GetAutomaticTerritoriesJobResult("job-1")
				if err != nil {
					b.Fatal(err)
				}
			}
			b.StopTimer()
			if string(result) != payload {
				b.Fatal("result bytes changed")
			}
		})
	}
}
