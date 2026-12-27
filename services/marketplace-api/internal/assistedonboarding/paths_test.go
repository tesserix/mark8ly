package assistedonboarding

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestValidatePath(t *testing.T) {
	cases := []struct {
		name, rel, ct string
		ok            bool
		max           int64
	}{
		{"csv", "data/products.csv", "text/csv", true, MaxDataFileBytes},
		{"xlsx", "data/catalogue.xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", true, MaxDataFileBytes},
		{"product image", "images/products/blue-shirt/1.jpg", "image/jpeg", true, MaxImageBytes},
		{"category image", "images/categories/shirts.png", "image/png", true, MaxImageBytes},
		{"brand logo", "images/brand/logo.webp", "image/webp", true, MaxImageBytes},
		{"traversal", "images/products/../x.jpg", "image/jpeg", false, 0},
		{"absolute", "/images/brand/logo.png", "image/png", false, 0},
		{"backslash", "images\\brand\\logo.png", "image/png", false, 0},
		{"svg refused", "images/brand/logo.svg", "image/svg+xml", false, 0},
		{"exe refused", "data/run.exe", "application/octet-stream", false, 0},
		{"unknown root", "docs/readme.csv", "text/csv", false, 0},
		{"any image folder", "images/random/a.jpg", "image/jpeg", true, MaxImageBytes},
		{"image directly in images", "images/a.jpg", "image/jpeg", true, MaxImageBytes},
		{"seller's own names", "images/Blue Linen Shirt/Front (2).jpg", "image/jpeg", true, MaxImageBytes},
		{"leading space", "images/ a.jpg", "image/jpeg", false, 0},
		{"policy pdf", "docs/returns.pdf", "application/pdf", true, MaxDataFileBytes},
		{"policy docx", "docs/terms.docx", "application/vnd.openxmlformats-officedocument.wordprocessingml.document", true, MaxDataFileBytes},
		{"nested doc", "docs/old/terms.pdf", "application/pdf", false, 0},
		{"executable doc", "docs/run.exe", "application/octet-stream", false, 0},
		{"nested data", "data/sub/a.csv", "text/csv", false, 0},
		{"content type mismatch", "images/brand/logo.png", "image/jpeg", false, 0},
		{"too deep", "images/products/a/b/c/d/e.jpg", "image/jpeg", false, 0},
		{"too long", "images/products/" + strings.Repeat("a", 250) + ".jpg", "image/jpeg", false, 0},
		{"hidden file", "images/brand/.env", "image/png", false, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			max, err := ValidatePath(tc.rel, tc.ct)
			if tc.ok {
				require.NoError(t, err)
				require.Equal(t, tc.max, max)
				return
			}
			require.Error(t, err)
		})
	}
}

func TestStorageKeyIsScopedToTenantAndRequest(t *testing.T) {
	require.Equal(t, "assisted-onboarding/t1/r1/data/a.csv", StorageKey("t1", "r1", "data/a.csv"))
}
