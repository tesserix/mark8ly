package media

import (
	"strings"
	"sync"
)

// A bucket served through a CDN (cdn.<base> on AWS) stores its public URLs as
// <base>/<key>, with no bucket segment. Set once at startup from
// MARKETPLACE_MEDIA_PUBLIC_BASE_URL; read by every URL builder and by the
// ownership check, so deletion recognises the URLs uploads now produce.
var publicBases sync.Map // bucket -> base without trailing slash

// SetPublicBase records the CDN base for bucket; "" removes it.
func SetPublicBase(bucket, base string) {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		publicBases.Delete(bucket)
		return
	}
	publicBases.Store(bucket, base)
}

func publicBase(bucket string) string {
	if v, ok := publicBases.Load(bucket); ok {
		return v.(string)
	}
	return ""
}

// PublicURL is the URL stored for an object in bucket: the CDN form when the
// bucket has one, the direct GCS form otherwise.
func PublicURL(bucket, key string) string {
	if base := publicBase(bucket); base != "" {
		return base + "/" + key
	}
	return publicURLHost + bucket + "/" + key
}
