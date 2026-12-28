package api

import (
	"net/http"

	shclickhouse "project/shared/clickhouse"
)

func (s *Server) registerClickHouse(mux *http.ServeMux) {
	mux.HandleFunc("POST /audit_log/write", s.handleAuditLogWrite)
	mux.HandleFunc("POST /historical_data/write", s.handleHistoricalDataWrite)
}

func (s *Server) handleAuditLogWrite(w http.ResponseWriter, r *http.Request) {
	var req auditLogWriteRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	entries := make([]shclickhouse.AuditEntry, 0, len(req.Entries))
	for _, e := range req.Entries {
		entries = append(entries, shclickhouse.AuditEntry{
			Timestamp: e.Timestamp,
			Level:     e.Level,
			Source:    e.Source,
			Message:   e.Message,
			Duration:  e.Duration,
		})
	}

	call(w, func() (any, error) {
		err := s.ch.WriteAuditLog(r.Context(), entries)
		return nil, err
	})
}

func (s *Server) handleHistoricalDataWrite(w http.ResponseWriter, r *http.Request) {
	var req historicalDataWriteRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	rows := make([]shclickhouse.SnapshotRow, 0, len(req.Rows))
	for _, row := range req.Rows {
		rows = append(rows, shclickhouse.SnapshotRow{
			Timestamp:      row.Timestamp,
			ItemID:         row.ItemID,
			PurchasePrice:  row.PurchasePrice,
			SalePrice:      row.SalePrice,
			PurchasesCount: row.PurchasesCount,
			SalesCount:     row.SalesCount,
		})
	}

	call(w, func() (any, error) {
		err := s.ch.WriteHistoricalData(r.Context(), rows, req.MissedUpdates)
		return nil, err
	})
}
