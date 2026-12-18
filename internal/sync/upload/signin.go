package upload

import (
	"log/slog"

	"github.com/Ruslan-Linuxoid/FastGD/internal/drive/quota"
)

func SignedIn(limits *quota.Quota, rows Rows, log *slog.Logger) {
	if !limits.SignedIn() {
		return
	}
	if err := rows.RetryNetFailures(); err != nil {
		log.Warn("bring forward what waited for the sign-in", "err", err)
	}
}
