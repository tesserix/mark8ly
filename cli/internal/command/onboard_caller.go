package command

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/mark8ly/onboard"
)

// retryDelay is the wait before attempt+1; a variable so tests skip the sleep.
var retryDelay = func(attempt int) time.Duration { return time.Duration(attempt*attempt) * 2 * time.Second }

var _ onboard.Caller = (*httpCaller)(nil)

// httpCaller runs onboard.Apply against the CLI's store API.
type httpCaller struct {
	c    *client
	s    session
	base string
}

// Call retries rate limits (and network errors on reads) up to four attempts.
func (h *httpCaller) Call(ctx context.Context, method, rel string, body any) (json.RawMessage, error) {
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return nil, err
		}
	}
	for attempt := 1; ; attempt++ {
		raw, err := h.c.request(ctx, method, h.base+rel, payload)
		var f *failure
		if err == nil || !errors.As(err, &f) || attempt >= 4 || !(f.Code == "rate_limited" || (method == "GET" && f.Code == "network_error")) {
			return raw, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(retryDelay(attempt)):
		}
	}
}

func (h *httpCaller) UploadProductImage(ctx context.Context, productID, filename string, data []byte, contentType string, position int) error {
	_, err := uploadImageData(ctx, h.c, h.s, productID, filename, data, contentType, "", position)
	return err
}

func (h *httpCaller) UploadBrandingAsset(ctx context.Context, kind, filename string, data []byte, contentType string) (string, error) {
	return brandingAssetURL(ctx, h.c, h.s, kind, filename, data, contentType)
}
