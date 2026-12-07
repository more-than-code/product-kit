package httpx

import (
	"encoding/json"
	"net/http"
)

// WriteJSON answers with status and v as JSON (Content-Type
// application/json; charset=utf-8). The body ends with a newline.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// WriteError answers a refusal in the family's answer shape
// (docs/api-answers.md): the status and {"error": code}, code a stable
// snake_case word a client can branch on ("not_found", "invalid_input"),
// never a sentence. fields adds extra members, such as "resetsAt"; nil adds
// none. An "error" member in fields is ignored: code is the error.
func WriteError(w http.ResponseWriter, status int, code string, fields map[string]any) {
	body := make(map[string]any, len(fields)+1)
	for k, v := range fields {
		body[k] = v
	}
	body["error"] = code
	WriteJSON(w, status, body)
}
