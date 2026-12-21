// Package s3scan handles the brief read denial between upload and scan completion.
package s3scan

import (
	"context"
	"errors"
	"time"

	"github.com/aws/smithy-go"
)

// Read retries only access denials. S3 cannot distinguish a pending verdict
// from a permanent denial here. Keep the caller context alive for streamed bodies.
func Read[T any](ctx context.Context, read func() (T, error)) (T, error) {
	for _, delay := range [...]time.Duration{250 * time.Millisecond, 500 * time.Millisecond, time.Second, 2 * time.Second, 2 * time.Second, 2 * time.Second} {
		value, err := read()
		var apiErr smithy.APIError
		if !errors.As(err, &apiErr) || (apiErr.ErrorCode() != "Forbidden" && apiErr.ErrorCode() != "AccessDenied") {
			return value, err
		}
		select {
		case <-ctx.Done():
			var zero T
			return zero, ctx.Err()
		case <-time.After(delay):
		}
	}
	return read()
}
