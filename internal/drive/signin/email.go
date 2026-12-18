package signin

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/Ruslan-Linuxoid/FastGD/internal/base/durable"
)

func EmailFile(token string) string {
	return strings.TrimSuffix(token, filepath.Ext(token)) + ".email"
}

func SaveEmail(token, email string) error {
	return durable.WriteFile(EmailFile(token), []byte(email+"\n"))
}

func ReadEmail(token string) (string, error) {
	data, err := os.ReadFile(EmailFile(token))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(data)), nil
}
