package command

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUploadTransfersImageWithoutBearerAndAttachesOnlyAfterSuccess(t *testing.T) {
	t.Parallel()
	var uploaded, attached bool
	key := "tenant-a/hash/image.png"
	blob := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Error("upload leaked API credentials")
		}
		if r.Method != "PUT" || r.Header.Get("Content-Type") != "image/png" {
			t.Error("incorrect image upload")
		}
		uploaded = true
		w.WriteHeader(200)
	}))
	defer blob.Close()
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/upload-url") {
			_ = json.NewEncoder(w).Encode(map[string]string{"url": blob.URL + "/" + key + "?signature=private", "storage_key": key})
		} else {
			if !uploaded {
				t.Error("attached image before upload")
			}
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["storage_key"] != key || body["alt"] != "Demo image" || strings.Contains(body["url"].(string), "signature") {
				t.Error("incorrect attachment")
			}
			attached = true
			w.WriteHeader(201)
			_, _ = w.Write([]byte(`{"id":"media-a","url":"https://cdn.example.test/image.png"}`))
		}
	}))
	defer api.Close()
	file := filepath.Join(t.TempDir(), "image.png")
	if err := os.WriteFile(file, []byte("\x89PNG\r\n\x1a\n"+strings.Repeat("x", 64)), 0600); err != nil {
		t.Fatal(err)
	}
	result, err := uploadImage(context.Background(), newClient(api.URL, "synthetic-grant"), session{Store: store{ID: "store-a"}}, "product-a", file, "Demo image", 0)
	if err != nil || !attached || bytes.Contains(result, []byte("signature")) {
		t.Fatalf("upload failed attached=%v err=%v", attached, err)
	}
}

func TestBrandingUploadSetsHeroUsingPublicURL(t *testing.T) {
	t.Parallel()
	key := "tenants/tenant-a/branding/hero/demo.png"
	storage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("leaked bearer")
		}
		w.WriteHeader(200)
	}))
	defer storage.Close()
	var saved bool
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "upload-url") {
			_ = json.NewEncoder(w).Encode(map[string]string{"upload_url": storage.URL + "/" + key + "?private=signature", "storage_key": key, "public_url": "https://cdn.dev.mark8ly.com/" + key})
			return
		}
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["hero_image_url"] != "https://cdn.dev.mark8ly.com/"+key {
			t.Error("incorrect hero URL")
		}
		saved = true
		_ = json.NewEncoder(w).Encode(body)
	}))
	defer api.Close()
	file := filepath.Join(t.TempDir(), "hero.png")
	if err := os.WriteFile(file, []byte("\x89PNG\r\n\x1a\n"+strings.Repeat("x", 64)), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := uploadBrandingImage(context.Background(), newClient(api.URL, "synthetic-grant"), session{Store: store{ID: "store-a"}}, "hero", file)
	if err != nil || !saved {
		t.Fatalf("branding upload failed: %v", err)
	}
}
