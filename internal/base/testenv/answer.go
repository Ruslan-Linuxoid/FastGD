package testenv

import (
	"encoding/json"
	"net/http"
)

func decodeAnswer(resp *http.Response, v any) error {
	if v == nil || resp.StatusCode == http.StatusNoContent {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(v)
}
