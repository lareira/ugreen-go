package mockugos

import (
	"encoding/json"
	"net/http"
	"time"
)

// envelope is the UGOS response envelope: {code, msg, data, time}, with an
// optional debug field on errors. Every response from the mock uses it, and
// the HTTP status is always 200 — the code lives in the envelope.
//
// Provisional until captured: time is Unix seconds, and error envelopes
// carry data: null.
type envelope struct {
	Code  int             `json:"code"`
	Msg   string          `json:"msg"`
	Data  json.RawMessage `json:"data"`
	Time  int64           `json:"time"`
	Debug string          `json:"debug,omitempty"`
}

// writeEnvelope writes an envelope with the given code, message, and data.
func writeEnvelope(w http.ResponseWriter, code int, msg string, data any) {
	writeEnvelopeDebug(w, code, msg, data, "")
}

// writeEnvelopeDebug writes an envelope with the given code, message, data,
// and debug field.
func writeEnvelopeDebug(w http.ResponseWriter, code int, msg string, data any, debug string) {
	var raw json.RawMessage
	if data != nil {
		b, err := json.Marshal(data)
		if err != nil {
			raw = json.RawMessage("null")
		} else {
			raw = b
		}
	}
	env := envelope{Code: code, Msg: msg, Data: raw, Time: time.Now().Unix(), Debug: debug}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(env)
}
