package api

import (
	"encoding/json"
	"net/http"
)

// Envelope is the single, fixed field set returned for every response.
// Every endpoint must use these exact fields and never mix an empty
// result with a service error.
type Envelope struct {
	Status    string      `json:"status"`
	Data      interface{} `json:"data"`
	Error     string      `json:"error"`
	ErrorCode string      `json:"errorCode"`
	Count     int         `json:"count"`
	TraceID   string      `json:"traceId"`
}

const (
	StatusOK    = "ok"
	StatusEmpty = "empty"
	StatusError = "error"
)

func writeJSON(w http.ResponseWriter, status int, env Envelope) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(env)
}

// writeOK returns data. An empty slice is a successful empty result and is
// reported with status "empty", never as an error.
func writeOK(w http.ResponseWriter, data interface{}, count int, traceID string) {
	if count == 0 {
		writeJSON(w, http.StatusOK, Envelope{
			Status: StatusEmpty, Data: []interface{}{}, Error: "", ErrorCode: "",
			Count: 0, TraceID: traceID,
		})
		return
	}
	writeJSON(w, http.StatusOK, Envelope{
		Status: StatusOK, Data: data, Error: "", ErrorCode: "",
		Count: count, TraceID: traceID,
	})
}

// writeError is the only path that populates error fields. Data is always
// emitted as an empty slice so callers can distinguish errors from empty data.
func writeError(w http.ResponseWriter, httpStatus int, code, message, traceID string) {
	writeJSON(w, httpStatus, Envelope{
		Status: StatusError, Data: []interface{}{},
		Error: message, ErrorCode: code, Count: 0, TraceID: traceID,
	})
}
