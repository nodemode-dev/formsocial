package hook

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/httpx"
)

func newSecret() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return "fsk_" + hex.EncodeToString(b)
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && n < len(s) && s[n]&0xC0 == 0x80 {
		n--
	}
	return s[:n]
}

func cleanName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", httpx.Fail(http.StatusBadRequest, "bad_name", "Give the hook a name.")
	}
	if len(name) > 80 {
		return "", httpx.Fail(http.StatusBadRequest, "bad_name", "The name is too long. Keep it under 80 characters.")
	}
	return name, nil
}

func notFound() error {
	return httpx.Fail(http.StatusNotFound, "not_found", "That hook does not exist. Reload the page.")
}

func notFoundDelivery() error {
	return httpx.Fail(http.StatusNotFound, "not_found", "That delivery does not exist. Reload the page.")
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
