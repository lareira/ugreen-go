package mockugos

import (
	"encoding/json"
	"net/http"
)

// envelope is the UGOS response envelope: {code, msg, data, time}, with an
// optional debug field on errors. Every response from the mock uses it, and
// the HTTP status is always 200 — the code lives in the envelope.
//
// Time is the per-request elapsed time in seconds, a float — as captured
// from the real NAS (e.g. 0.000471424). The mock stands in with the seconds
// since the server started; error envelopes carry data: null.
type envelope struct {
	Code  int             `json:"code"`
	Msg   string          `json:"msg"`
	Data  json.RawMessage `json:"data"`
	Time  float64         `json:"time"`
	Debug string          `json:"debug,omitempty"`
}

// writeEnvelope writes an envelope with the given code, message, data, and
// elapsed time in seconds.
func writeEnvelope(w http.ResponseWriter, code int, msg string, data any, elapsed float64) {
	writeEnvelopeStatus(w, http.StatusOK, code, msg, data, "", elapsed)
}

// writeEnvelopeDebug writes an envelope with the given code, message, data,
// debug field, and elapsed time in seconds.
func writeEnvelopeDebug(w http.ResponseWriter, code int, msg string, data any, debug string, elapsed float64) {
	writeEnvelopeStatus(w, http.StatusOK, code, msg, data, debug, elapsed)
}

// writeEnvelopeStatus writes an envelope with the given HTTP status, code,
// message, data, debug field, and elapsed time in seconds.
func writeEnvelopeStatus(w http.ResponseWriter, httpStatus, code int, msg string, data any, debug string, elapsed float64) {
	var raw json.RawMessage
	if data != nil {
		b, err := json.Marshal(data)
		if err != nil {
			raw = json.RawMessage("null")
		} else {
			raw = b
		}
	}
	env := envelope{Code: code, Msg: msg, Data: raw, Time: elapsed, Debug: debug}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(httpStatus)
	_ = json.NewEncoder(w).Encode(env)
}
