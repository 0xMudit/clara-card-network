package adminapi

import (
	"context"
	"encoding/csv"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"
)

type exportStore struct {
	limit, offset int
	events        []AuditEvent
	err           error
}

func (s *exportStore) Transactions(_ context.Context, limit, offset int) (Page[AuditEvent], error) {
	s.limit, s.offset = limit, offset
	return Page[AuditEvent]{Items: s.events}, s.err
}

func TestTransactionExport(t *testing.T) {
	store := &exportStore{events: []AuditEvent{{
		STAN: "000123", MTI: "0100", PAN: "123456******7890", Amount: "00000120", ResponseCode: "00",
		Destination: "West, \"Branch\"", CreatedAt: time.Date(2026, 1, 1, 1, 0, 0, 0, time.FixedZone("UTC+1", 3600)),
	}, {Destination: " =1+1"}}}
	w := httptest.NewRecorder()
	transactionExport(store)(w, httptest.NewRequest(http.MethodGet, "/api/v1/transactions/export?format=csv&limit=2&offset=7", nil))
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "text/csv; charset=utf-8" || store.limit != 2 || store.offset != 7 {
		t.Fatalf("status %d, headers %v, pagination %d/%d", w.Code, w.Header(), store.limit, store.offset)
	}
	rows, err := csv.NewReader(w.Body).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"stan", "mti", "pan_masked", "amount", "response_code", "destination", "created_at"},
		{"000123", "0100", "123456******7890", "00000120", "00", "West, \"Branch\"", "2026-01-01T00:00:00Z"},
		{"", "", "", "", "", "' =1+1", "0001-01-01T00:00:00Z"},
	}
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("unexpected CSV: %q", rows)
	}
}

func TestTransactionExportEmptyAndErrors(t *testing.T) {
	for _, tc := range []struct {
		query  string
		err    error
		status int
	}{
		{"", nil, 200}, {"?format=pdf", nil, 400}, {"?offset=-1", nil, 400}, {"?limit=-1", nil, 400}, {"", errors.New("store unavailable"), 500},
	} {
		store := &exportStore{err: tc.err}
		w := httptest.NewRecorder()
		transactionExport(store)(w, httptest.NewRequest(http.MethodGet, "/api/v1/transactions/export"+tc.query, nil))
		if w.Code != tc.status {
			t.Errorf("%q: got %d, want %d", tc.query, w.Code, tc.status)
		}
		if tc.status == 200 && (store.limit != 50 || store.offset != 0 || w.Body.String() != "stan,mti,pan_masked,amount,response_code,destination,created_at\n") {
			t.Errorf("unexpected default page: %q", w.Body.String())
		}
		if tc.status != 200 && w.Header().Get("Content-Disposition") != "" {
			t.Error("error returned as a download")
		}
	}
}
