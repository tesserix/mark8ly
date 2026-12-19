package assistedonboarding

import (
	"path"
	"regexp"
	"strings"

	"github.com/mark8ly/marketplace-api/pkg/apperrors"
)

const (
	MaxFiles         = 1500
	MaxTotalBytes    = int64(2) << 30
	MaxDataFileBytes = int64(10) << 20
	MaxImageBytes    = int64(15) << 20
	MaxNoteRunes     = 2000
	maxPathDepth     = 6
	maxPathLen       = 200
)

var segmentRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,79}$`)

var imageSections = map[string]bool{
	"products": true, "categories": true, "brand": true, "storefront": true, "other": true,
}

var dataTypes = map[string][]string{
	".csv":  {"text/csv", "application/vnd.ms-excel", "text/plain"},
	".xlsx": {"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"},
}

var imageTypes = map[string]string{
	".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png",
	".webp": "image/webp", ".gif": "image/gif",
}

// ValidatePath checks a merchant-supplied relative path against the layout
// data/<file> or images/<section>/<...>/<file>, and returns its size cap.
func ValidatePath(rel, contentType string) (maxBytes int64, err error) {
	bad := func(msg string) error { return apperrors.ValidationFailed("path", msg) }
	if rel == "" || len(rel) > maxPathLen || strings.ContainsAny(rel, "\\\x00") {
		return 0, bad("path is empty, too long or contains invalid characters")
	}
	segs := strings.Split(rel, "/")
	if len(segs) < 2 || len(segs) > maxPathDepth {
		return 0, bad("path must look like data/<file> or images/<section>/<file>")
	}
	for _, s := range segs {
		if !segmentRe.MatchString(s) || strings.Contains(s, "..") {
			return 0, bad("path segments may only use letters, digits, dot, dash and underscore")
		}
	}
	ext := strings.ToLower(path.Ext(rel))
	switch segs[0] {
	case "data":
		if len(segs) != 2 {
			return 0, bad("data files go directly under data/")
		}
		allowed, ok := dataTypes[ext]
		if !ok {
			return 0, apperrors.UnsupportedMediaType(rel, contentType)
		}
		if !contains(allowed, contentType) {
			return 0, apperrors.UnsupportedMediaType(rel, contentType)
		}
		return MaxDataFileBytes, nil
	case "images":
		if len(segs) < 3 || !imageSections[segs[1]] {
			return 0, bad("images go under images/products, categories, brand, storefront or other")
		}
		want, ok := imageTypes[ext]
		if !ok || contentType != want {
			return 0, apperrors.UnsupportedMediaType(rel, contentType)
		}
		return MaxImageBytes, nil
	}
	return 0, bad("path must start with data/ or images/")
}

func contains(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}

// StorageKey places a file under its request in the private bucket.
func StorageKey(tenantID, requestID, rel string) string {
	return "assisted-onboarding/" + tenantID + "/" + requestID + "/" + rel
}
