package shipping

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
)

const selectionPrefix = "ship:v1:"

// EncodeSelection carries account and carrier identity through checkout repricing.
// This is an identifier, not an authorization token; callers must re-quote it.
func EncodeSelection(connection, carrierID, service string) string {
	data, _ := json.Marshal([3]string{connection, carrierID, service})
	return selectionPrefix + base64.RawURLEncoding.EncodeToString(data)
}

func DecodeSelection(selection string) (connection, carrierID, service string, err error) {
	if !strings.HasPrefix(selection, selectionPrefix) {
		return "", "", selection, nil
	}
	invalid := errors.New("shipping: invalid service selection")
	if len(selection) > 1024 {
		return "", "", "", invalid
	}
	data, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(selection, selectionPrefix))
	if err != nil {
		return "", "", "", invalid
	}
	var parts []string
	if json.Unmarshal(data, &parts) != nil || len(parts) != 3 || parts[0] == "" || parts[2] == "" {
		return "", "", "", invalid
	}
	return parts[0], parts[1], parts[2], nil
}
