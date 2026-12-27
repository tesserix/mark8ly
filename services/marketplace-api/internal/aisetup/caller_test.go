package aisetup

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestUploadedPhotoLeavesAltUnset(t *testing.T) {
	blob := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer blob.Close()
	var created map[string]any
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if strings.HasSuffix(r.URL.Path, "/upload-url") {
			_, _ = w.Write([]byte(`{"url":"` + blob.URL + `/k?sig=x","storage_key":"k"}`))
			return
		}
		_ = json.Unmarshal(body, &created)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"data":{}}`))
	})
	c := &RouterCaller{Handler: api, Base: "/api/v1/admin/stores/s1/", HTTP: blob.Client()}
	if err := c.UploadProductImage(context.Background(), "p1", "a.png", []byte("png"), "image/png", 0); err != nil {
		t.Fatal(err)
	}
	if _, ok := created["alt"]; ok {
		t.Errorf("alt sent as %q; leave it unset so the storefront falls back to the product title", created["alt"])
	}
}
