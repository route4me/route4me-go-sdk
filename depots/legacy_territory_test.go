package depots_test

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/depots"
)

const legacyTerritoryPath = "/depot.php/territory/api/v1.0/territory/"

type legacyTerritoryFixture struct {
	base   string
	fields url.Values
	calls  int
	status int
	header http.Header
	body   *jobReadBody
}

func newLegacyTerritoryFixture(vendors string, stores *string, status int, payload []byte) *legacyTerritoryFixture {
	fields := url.Values{"vendors": {vendors}}
	if stores != nil {
		fields.Set("stores", *stores)
	}
	return &legacyTerritoryFixture{
		base:   "https://route4me.com",
		fields: fields,
		status: status,
		header: http.Header{"Location": {"https://unused.invalid/redirect"}, "X-Receipt": {"first", "second"}},
		body:   &jobReadBody{Reader: bytes.NewReader(payload)},
	}
}

func (f *legacyTerritoryFixture) RoundTrip(r *http.Request) (*http.Response, error) {
	f.calls++
	if r.Body == nil {
		return nil, errors.New("missing territory request body")
	}
	defer r.Body.Close()
	query := url.Values{"api_key": {mutationKey}}
	if f.calls != 1 || r.Method != http.MethodPost || r.URL.String() != f.base+legacyTerritoryPath+"?"+query.Encode() ||
		r.GetBody != nil || r.Header.Get("Authorization") != "" || r.Header.Get("Accept") != "" {
		return nil, errors.New("unexpected territory request")
	}
	form, err := r.MultipartReader()
	if err != nil {
		return nil, err
	}
	fields := url.Values{}
	for {
		part, err := form.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if part.FileName() != "" || part.Header.Get("Content-Type") != "" {
			return nil, errors.New("territory field encoded as file or typed data")
		}
		data, err := io.ReadAll(part)
		if err != nil {
			return nil, err
		}
		fields.Add(part.FormName(), string(data))
	}
	if !reflect.DeepEqual(fields, f.fields) {
		return nil, errors.New("unexpected territory form fields")
	}
	return &http.Response{Request: r, StatusCode: f.status, Header: f.header, Body: f.body}, nil
}

func TestLegacyDepotTerritoryCreate(t *testing.T) {
	const vendors = "  007,雪 +&%  "
	empty, stores := "", "first\r\n第二 +/&% "
	for _, tc := range []struct {
		name      string
		stores    *string
		status    int
		customURL bool
	}{
		{"vendors only", nil, 204, false},
		{"empty stores", &empty, 201, true},
		{"both fields", &stores, 202, false},
		{"redirect", nil, 303, false},
		{"temporary redirect", &stores, 307, false},
		{"server validation", nil, 422, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			payload := []byte{0, 255, 128, 10}
			if tc.status == 204 {
				payload = nil
			}
			fixture := newLegacyTerritoryFixture(vendors, tc.stores, tc.status, payload)
			service := depots.NewLegacyTerritoryService(mutationKey)
			if tc.customURL {
				fixture.base = "https://example.invalid/prefix"
				service.Client.BaseURL = fixture.base
			}
			service.Client.Client.Transport = fixture
			response, err := service.Create(vendors, tc.stores)
			if tc.status < 300 && err != nil || tc.status >= 300 && !errors.Is(err, route4me.InvalidStatusCode) {
				t.Fatalf("unexpected error for HTTP %d: %v", tc.status, err)
			}
			if response == nil || response.StatusCode != tc.status || !bytes.Equal(response.Body, payload) ||
				fixture.calls != 1 || fixture.body.closed != 1 {
				t.Fatal("territory receipt, send count or body closure changed")
			}
			fixture.header["X-Receipt"][0] = "changed"
			if !reflect.DeepEqual(response.Header.Values("X-Receipt"), []string{"first", "second"}) {
				t.Fatal("territory receipt lost header values or shares transport storage")
			}
			if len(payload) > 0 {
				response.Body[0]++
				if payload[0] != 0 {
					t.Fatal("territory receipt shares the transport's response bytes")
				}
			}
		})
	}
}

func TestLegacyDepotTerritoryValidation(t *testing.T) {
	service := depots.NewLegacyTerritoryService(mutationKey)
	fixture := newLegacyTerritoryFixture("7", nil, 200, nil)
	service.Client.Client.Transport = fixture
	for _, vendors := range []string{"", " \t\r\n"} {
		if response, err := service.Create(vendors, nil); err == nil || response != nil || fixture.calls != 0 {
			t.Fatal("empty vendors reached transport")
		}
	}
	service.Client.APIKey = ""
	if response, err := service.Create("7", nil); err == nil || response != nil || fixture.calls != 0 {
		t.Fatal("missing API key reached transport")
	}
}

func TestLegacyDepotTerritoryReadFailure(t *testing.T) {
	service := depots.NewLegacyTerritoryService(mutationKey)
	fixture := newLegacyTerritoryFixture("7", nil, 500, nil)
	fixture.body.Reader = io.MultiReader(strings.NewReader("partial"), jobReadFailure{})
	service.Client.Client.Transport = fixture
	response, err := service.Create("7", nil)
	if !errors.Is(err, io.ErrUnexpectedEOF) || response == nil || response.StatusCode != 500 || string(response.Body) != "partial" ||
		fixture.calls != 1 || fixture.body.closed != 1 {
		t.Fatal("failed read lost partial receipt or original error")
	}
}

func ExampleLegacyTerritoryService_Create() {
	service := depots.NewLegacyTerritoryService(mutationKey)
	stores := "42"
	service.Client.Client.Transport = newLegacyTerritoryFixture("7", &stores, 202, nil)
	response, err := service.Create("7", &stores)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(response.StatusCode)
	// Output: 202
}
