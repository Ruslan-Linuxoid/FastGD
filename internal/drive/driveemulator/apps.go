package driveemulator

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
)

const appHeader = "X-Emulator-App"

type otherApp struct{ w http.ResponseWriter }

func (o otherApp) serve(h http.Handler, r *http.Request) {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	body := rec.Body.Bytes()
	if strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
		var v any
		if err := json.Unmarshal(body, &v); err == nil {
			if out, err := json.Marshal(withoutAppProperties(v)); err == nil {
				body = out
			}
		}
	}
	for k, vals := range rec.Header() {
		if k != "Content-Length" {
			o.w.Header()[k] = vals
		}
	}
	o.w.WriteHeader(rec.Code)
	_, _ = bytes.NewReader(body).WriteTo(o.w)
}

func withoutAppProperties(v any) any {
	switch v := v.(type) {
	case map[string]any:
		delete(v, "appProperties")
		for k, inner := range v {
			v[k] = withoutAppProperties(inner)
		}
	case []any:
		for i, inner := range v {
			v[i] = withoutAppProperties(inner)
		}
	}
	return v
}
