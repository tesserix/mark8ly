package command

import (
	"io"
	"strings"
)

func credential(in io.Reader, explicitStdin bool) (string, error) {
	if !explicitStdin {
		return "", fail("token_required", "use browser login, or pipe a token with --token-stdin", 2)
	}
	raw, err := io.ReadAll(io.LimitReader(in, 16385))
	if err != nil || len(raw) > 16384 {
		return "", fail("invalid_token", "token input is unreadable or exceeds 16 KiB", 2)
	}
	token := strings.TrimSpace(string(raw))
	if token == "" || strings.ContainsAny(token, " \t\r\n") {
		return "", fail("invalid_token", "provide one Mark8ly CLI grant", 2)
	}
	return token, nil
}
