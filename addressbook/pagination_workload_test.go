package addressbook_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/route4me/route4me-go-sdk"
	"github.com/route4me/route4me-go-sdk/addressbook"
)

type paginationWorkloadPage struct {
	number            int
	count             int
	payload           []byte
	status            int
	readErr           error
	errorWithLastRead bool
}

func makePaginationWorkloadPage(tb testing.TB, number, count int) paginationWorkloadPage {
	tb.Helper()
	rows := make([]addressbook.V5ContactFields, count)
	for i := range rows {
		// Descending IDs make server order distinct from a sorted result.
		rows[i] = addressbook.V5ContactFields{
			"address_id": json.RawMessage(strconv.FormatInt(9007199254740993+int64(count-i), 10)),
			"extra":      json.RawMessage(`{"precise":0.1234567890123456789,"nullable":null}`),
			"padding":    json.RawMessage(`"` + strings.Repeat("x", 128) + `"`),
		}
	}
	payload, err := json.Marshal(struct {
		Results     []addressbook.V5ContactFields `json:"results"`
		Fields      []string                      `json:"fields"`
		Total       json.Number                   `json:"total"`
		CurrentPage int                           `json:"current_page"`
		LastPage    int                           `json:"last_page"`
		PerPage     int                           `json:"per_page"`
	}{rows, []string{"address_alias", "address_id", "address_alias"}, "9007199254740995", number, 99, count})
	if err != nil {
		tb.Fatal(err)
	}
	return paginationWorkloadPage{number: number, count: count, payload: payload, status: http.StatusOK}
}

type paginationWorkloadBody struct {
	page     paginationWorkloadPage
	fixture  *paginationWorkloadTransport
	position int
}

func (body *paginationWorkloadBody) Read(dst []byte) (int, error) {
	body.fixture.reads++
	terminal := body.page.readErr
	if terminal == nil {
		terminal = io.EOF
	}
	if body.position == len(body.page.payload) {
		return 0, terminal
	}
	if body.fixture.fragment > 0 && len(dst) > body.fixture.fragment {
		dst = dst[:body.fixture.fragment]
	}
	n := copy(dst, body.page.payload[body.position:])
	body.position += n
	body.fixture.bytesRead += int64(n)
	if body.page.errorWithLastRead && body.position == len(body.page.payload) {
		return n, terminal
	}
	return n, nil
}

func (body *paginationWorkloadBody) Close() error {
	body.fixture.closed++
	return nil
}

type paginationWorkloadTransport struct {
	pages     []paginationWorkloadPage
	queries   []string
	fragment  int
	calls     int
	closed    int
	reads     int
	bytesRead int64
}

// A bounded, sequential fixture: each call gets its own reader over immutable
// payload bytes. It never delegates requests, stores responses or fetches links.
func (fixture *paginationWorkloadTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	index := fixture.calls % len(fixture.pages)
	fixture.calls++
	if request.Method != http.MethodGet || request.URL.Scheme != "https" || request.URL.Host != "example.invalid" ||
		request.URL.Path != "/modules/api/v5.0/address-book/addresses/index/pagination" ||
		request.URL.RawQuery != fixture.queries[index] || request.Body != http.NoBody || request.ContentLength != 0 ||
		request.Header.Get("Content-Type") != "" || request.Header.Get("Authorization") != "" {
		return nil, errors.New("unexpected pagination workload request")
	}
	page := fixture.pages[index]
	return &http.Response{
		StatusCode: page.status, ContentLength: int64(len(page.payload)), Request: request,
		Body: &paginationWorkloadBody{page: page, fixture: fixture},
	}, nil
}

func paginationWorkloadService(pages []paginationWorkloadPage, fragment int) (*addressbook.V5Service, *paginationWorkloadTransport, []addressbook.V5PageQuery) {
	fixture := &paginationWorkloadTransport{pages: pages, fragment: fragment}
	queries := make([]addressbook.V5PageQuery, len(pages))
	fields, text := "address_alias,address_id,address_alias", "synthetic +&?scope"
	for i := range pages {
		queries[i] = addressbook.V5PageQuery{Page: &pages[i].number, PerPage: &pages[i].count, Fields: &fields, Query: &text}
		fixture.queries = append(fixture.queries, url.Values{
			"api_key": {"synthetic-key"}, "format": {"json"}, "page": {strconv.Itoa(pages[i].number)},
			"per_page": {strconv.Itoa(pages[i].count)}, "fields": {fields}, "query": {text},
		}.Encode())
	}
	service := addressbook.NewV5ServiceWithOptions("synthetic-key", 0, "https://example.invalid/modules")
	service.Client.Client.Transport = fixture
	return service, fixture, queries
}

func checkPaginationWorkloadPage(tb testing.TB, want paginationWorkloadPage, got *addressbook.V5ContactPage) {
	tb.Helper()
	if got == nil || len(got.Results) != want.count || got.CurrentPage == nil || got.CurrentPage.String() != strconv.Itoa(want.number) ||
		got.LastPage == nil || got.LastPage.String() != "99" || got.PerPage == nil || got.PerPage.String() != strconv.Itoa(want.count) ||
		got.Total == nil || got.Total.String() != "9007199254740995" || strings.Join(got.Fields, ",") != "address_alias,address_id,address_alias" {
		tb.Fatal("page contents or pagination metadata changed")
	}
	for i, row := range got.Results {
		if string(row["address_id"]) != strconv.FormatInt(9007199254740993+int64(want.count-i), 10) ||
			string(row["extra"]) != `{"precise":0.1234567890123456789,"nullable":null}` {
			tb.Fatal("row order or exact raw fields changed")
		}
	}
}

func TestContactPaginationWorkloads(t *testing.T) {
	for _, fragment := range []int{0, 1, 17, 4096} {
		t.Run(fmt.Sprintf("fragment_%d", fragment), func(t *testing.T) {
			pages := []paginationWorkloadPage{
				makePaginationWorkloadPage(t, 4, 1024), makePaginationWorkloadPage(t, 1, 0),
				makePaginationWorkloadPage(t, 4, 1), makePaginationWorkloadPage(t, 2, 1),
			}
			// Exercise readers returning final bytes and EOF together as well.
			pages[2].errorWithLastRead = true
			service, fixture, queries := paginationWorkloadService(pages, fragment)
			var retained []*addressbook.V5ContactPage
			var wantBytes int64
			// Caller chooses 4, 1, 4, continues after an empty page, then stops
			// before page 2 even though every response advertises last_page 99.
			for i := 0; i < 3; i++ {
				before, _ := json.Marshal(queries[i])
				page, err := service.ListPage(&queries[i])
				if err != nil {
					t.Fatal(err)
				}
				checkPaginationWorkloadPage(t, pages[i], page)
				retained = append(retained, page)
				wantBytes += int64(len(pages[i].payload))
				after, _ := json.Marshal(queries[i])
				if fixture.calls != i+1 || fixture.closed != i+1 || fixture.bytesRead != wantBytes || !bytes.Equal(before, after) {
					t.Fatal("request count, closure, query ownership or complete read changed")
				}
			}
			if retained[1].Results == nil || fixture.calls != 3 || fixture.closed != 3 {
				t.Fatal("empty page or caller stopping behavior changed")
			}
			// Later reads and mutations cannot overwrite earlier decoded raw fields.
			retained[2].Results[0]["extra"][0] = 'X'
			for i := range pages[0].payload {
				pages[0].payload[i] = 'X'
			}
			checkPaginationWorkloadPage(t, pages[0], retained[0])
		})
	}
}

func TestContactPaginationWorkloadsReadFailures(t *testing.T) {
	for _, tc := range []struct {
		name              string
		status            int
		readErr           error
		truncate          bool
		errorWithLastRead bool
	}{
		{"partial read", 200, io.ErrUnexpectedEOF, true, false},
		{"partial error response", 500, io.ErrUnexpectedEOF, true, false},
		{"final bytes with error", 200, io.ErrUnexpectedEOF, false, true},
		{"malformed JSON", 200, nil, true, false},
		{"HTTP error", 500, nil, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pages := []paginationWorkloadPage{makePaginationWorkloadPage(t, 1, 1), makePaginationWorkloadPage(t, 2, 1), makePaginationWorkloadPage(t, 3, 1)}
			pages[1].status, pages[1].readErr, pages[1].errorWithLastRead = tc.status, tc.readErr, tc.errorWithLastRead
			if tc.truncate {
				pages[1].payload = pages[1].payload[:len(pages[1].payload)/2]
			}
			service, fixture, queries := paginationWorkloadService(pages, 7)
			first, err := service.ListPage(&queries[0])
			if err != nil {
				t.Fatal(err)
			}
			failed, err := service.ListPage(&queries[1])
			if failed != nil || err == nil || fixture.calls != 2 || fixture.closed != 2 {
				t.Fatal("failed page was returned, retried or left open")
			}
			if tc.readErr != nil {
				if !errors.Is(err, tc.readErr) || errors.Is(err, route4me.InvalidStatusCode) {
					t.Fatal("body-read error precedence changed")
				}
			} else if tc.status != 200 {
				var httpErr *addressbook.HTTPError
				if !errors.As(err, &httpErr) || httpErr.StatusCode != tc.status || !bytes.Equal(httpErr.Body, pages[1].payload) {
					t.Fatal("fragmented HTTP error body changed")
				}
			}
			// Recovery is an explicit caller request, never an SDK retry.
			last, err := service.ListPage(&queries[2])
			if err != nil || fixture.calls != 3 || fixture.closed != 3 {
				t.Fatalf("caller recovery failed: %v", err)
			}
			checkPaginationWorkloadPage(t, pages[0], first)
			checkPaginationWorkloadPage(t, pages[2], last)
		})
	}
}
