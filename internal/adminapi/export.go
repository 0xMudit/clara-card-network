package adminapi

import (
	"context"
	"encoding/csv"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type transactionReader interface {
	Transactions(context.Context, int, int) (Page[AuditEvent], error)
}

func transactionExport(store transactionReader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if format := queryString(r, "format"); format != "" && format != "csv" {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("unsupported export format"))
			return
		}
		limit, offset := queryInt(r, "limit", 50), queryInt(r, "offset", 0)
		if limit < 0 || offset < 0 {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("limit and offset must be non-negative"))
			return
		}
		page, err := store.Transactions(r.Context(), limit, offset)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}

		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="transactions.csv"`)
		out := csv.NewWriter(w)
		if err := out.Write([]string{"stan", "mti", "pan_masked", "amount", "response_code", "destination", "created_at"}); err != nil {
			return
		}
		for _, event := range page.Items {
			row := []string{event.STAN, event.MTI, event.PAN, event.Amount, event.ResponseCode, event.Destination, event.CreatedAt.UTC().Format(time.RFC3339Nano)}
			for i, value := range row {
				// CSV quoting alone does not stop spreadsheets from evaluating formulas.
				if trimmed := strings.TrimSpace(value); trimmed != "" && strings.ContainsAny(trimmed[:1], "=+-@") {
					row[i] = "'" + value
				}
			}
			if err := out.Write(row); err != nil {
				return
			}
		}
		out.Flush()
	}
}
