package driveemulator

import (
	"io"
	"net/http"
)

const TokenPath = "/token"

func (e *api) handleToken(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if e.Limits.SignInRefused() {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"error":"invalid_grant","error_description":"Token has been expired or revoked."}`)
		return
	}
	_, _ = io.WriteString(w, `{"access_token":"emulated","token_type":"Bearer","expires_in":3600}`)
}
