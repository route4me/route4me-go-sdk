package addressbook

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

func TestServiceReturnsDecodedResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			io.WriteString(w, `{"results":[{"address_id":42}],"total":7}`)
		case http.MethodDelete:
			io.WriteString(w, `{"status":true}`)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer server.Close()

	service := &Service{Client: route4me.NewClientWithOptions("test", time.Second, server.URL)}
	contacts, total, err := service.Get(&Query{})
	if err != nil || len(contacts) != 1 || contacts[0].ID != 42 || total != 7 {
		t.Fatalf("Get returned %v, %d, %v", contacts, total, err)
	}
	deleted, err := service.Delete([]string{"42"})
	if err != nil || !deleted {
		t.Fatalf("Delete returned %t, %v", deleted, err)
	}
}
