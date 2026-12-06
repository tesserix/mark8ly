package media_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mark8ly/marketplace-api/internal/media"
)

func withCDN(t *testing.T, bucket, base string) {
	t.Helper()
	media.SetPublicBase(bucket, base)
	t.Cleanup(func() { media.SetPublicBase(bucket, "") })
}

func TestPublicURL_UsesTheCDNWhenTheBucketHasOne(t *testing.T) {
	require.Equal(t, "https://storage.googleapis.com/b/users/u1/a.png", media.PublicURL("b", "users/u1/a.png"))
	withCDN(t, "b", "https://cdn.dev.mark8ly.com/")
	require.Equal(t, "https://cdn.dev.mark8ly.com/users/u1/a.png", media.PublicURL("b", "users/u1/a.png"))
}

func TestKeyFromOwnBucketURL_AcceptsTheBucketsCDN(t *testing.T) {
	withCDN(t, ourBucket, "https://cdn.dev.mark8ly.com")
	key, ok := media.KeyFromOwnBucketURL(ourBucket, "https://cdn.dev.mark8ly.com/tenants/t1/products/media/x.jpg?v=1")
	require.True(t, ok)
	require.Equal(t, "tenants/t1/products/media/x.jpg", key)

	// Legacy GCS rows still resolve after the move.
	_, ok = media.KeyFromOwnBucketURL(ourBucket, "https://storage.googleapis.com/"+ourBucket+"/users/u1/a.png")
	require.True(t, ok)

	for _, u := range []string{
		"https://cdn.dev.mark8ly.com.evil.com/tenants/t1/x.jpg", // host prefix trick
		"https://cdn.dev.mark8ly.com/../tenants/x.jpg",
		"https://cdn.mark8ly.com/tenants/t1/x.jpg", // another stage's CDN
	} {
		_, ok := media.KeyFromOwnBucketURL(ourBucket, u)
		require.False(t, ok, u)
	}
	// Prefixes still apply through the CDN: artwork never lives in the public bucket.
	_, ok = media.KeyFromBucketURLWithPrefixes(ourBucket, "https://cdn.dev.mark8ly.com/buyer-uploads/x.jpg", media.ProductPrefixes)
	require.False(t, ok)
}

func TestKeyFromOwnBucketURL_CDNBelongsOnlyToItsBucket(t *testing.T) {
	withCDN(t, ourBucket, "https://cdn.dev.mark8ly.com")
	_, ok := media.KeyFromOwnBucketURL("private-artwork", "https://cdn.dev.mark8ly.com/tenants/t1/x.jpg")
	require.False(t, ok)
}
