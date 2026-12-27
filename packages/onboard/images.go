package onboard

import (
	"io"
	"io/fs"
	"net/http"
	"path"
	"sort"
	"strconv"
	"strings"
)

const maxImageBytes = 20 * 1024 * 1024

var imageExt = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".webp": true}

// ProductImageFiles lists products/<code>/ in numeric order (1.jpg, 2.jpg, 10.jpg).
func ProductImageFiles(images fs.FS, code string) []string {
	if images == nil {
		return nil
	}
	entries, err := fs.ReadDir(images, path.Join("products", code))
	if err != nil {
		return nil
	}
	var files []string
	for _, e := range entries {
		if !e.IsDir() && imageExt[strings.ToLower(path.Ext(e.Name()))] {
			files = append(files, e.Name())
		}
	}
	sort.Slice(files, func(i, j int) bool {
		a, errA := strconv.Atoi(strings.TrimSuffix(files[i], path.Ext(files[i])))
		b, errB := strconv.Atoi(strings.TrimSuffix(files[j], path.Ext(files[j])))
		if errA == nil && errB == nil && a != b {
			return a < b
		}
		return files[i] < files[j]
	})
	return files
}

// readImage reads one image (PNG, JPEG or WebP, at most 20 MiB) from the images folder.
func readImage(images fs.FS, name string) ([]byte, string, error) {
	f, err := images.Open(name)
	if err != nil {
		return nil, "", &Error{Code: "invalid_image", Message: "cannot open image file"}
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxImageBytes+1))
	if err != nil || len(data) > maxImageBytes {
		return nil, "", &Error{Code: "invalid_image", Message: "image exceeds 20 MiB or cannot be read"}
	}
	contentType := http.DetectContentType(data)
	if contentType != "image/png" && contentType != "image/jpeg" && contentType != "image/webp" {
		return nil, "", &Error{Code: "invalid_image", Message: "upload supports PNG, JPEG and WebP images"}
	}
	return data, contentType, nil
}
