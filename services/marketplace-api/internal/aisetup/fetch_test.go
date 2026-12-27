package aisetup

import (
	"archive/zip"
	"bytes"
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFetchBlocksPrivateAddresses(t *testing.T) {
	f := NewFetcher()
	for _, u := range []string{
		"http://example.com/",             // not https
		"https://127.0.0.1/",              // loopback
		"https://10.1.2.3/",               // private
		"https://169.254.169.254/latest/", // cloud metadata
		"https://[::1]/",                  // v6 loopback
		"https://[fd00::1]/",              // v6 unique local
		"https://100.64.0.1/",             // carrier-grade NAT
		"https://user:pw@example.com/",    // credentials in the URL
		"https://internal.test/",          // resolves to a private address
	} {
		f.resolve = func(context.Context, string) ([]net.IP, error) { return []net.IP{net.ParseIP("10.0.0.7")}, nil }
		if _, err := f.FetchSite(context.Background(), u); err == nil {
			t.Errorf("%s: fetched, want refused", u)
		}
	}
}

func TestFetchRefusesRedirectToPrivate(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://metadata.internal/", http.StatusFound)
	}))
	defer srv.Close()
	f := NewFetcher()
	f.client.Transport.(*http.Transport).TLSClientConfig = srv.Client().Transport.(*http.Transport).TLSClientConfig
	f.resolve = func(_ context.Context, host string) ([]net.IP, error) {
		if host == "example.com" {
			return []net.IP{net.ParseIP("127.0.0.1")}, nil
		}
		return []net.IP{net.ParseIP("169.254.169.254")}, nil
	}
	f.allow = func(ip net.IP) bool { return ip.IsLoopback() } // the test server only
	port := srv.Listener.Addr().(*net.TCPAddr).Port
	f.port = port
	pages, err := f.FetchSite(context.Background(), "https://example.com/")
	if err == nil && len(pages) > 0 {
		t.Fatalf("followed a redirect to a metadata address: %+v", pages)
	}
}

func TestFetchReadsTextPages(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		switch r.URL.Path {
		case "/":
			w.Write([]byte(`<html><head><title>Acme</title><script>var x=1</script></head><body><h1>Hand-made bags</h1><a href="/pages/returns">Returns</a><a href="/about-us">About</a><a href="https://other.example/x">x</a></body></html>`))
		case "/pages/returns":
			w.Write([]byte(`<p>Returns within 30 days.</p>`))
		case "/about-us":
			w.Write([]byte(`<p>Family run since 1999.</p>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	f := NewFetcher()
	f.client.Transport.(*http.Transport).TLSClientConfig = srv.Client().Transport.(*http.Transport).TLSClientConfig
	f.resolve = func(context.Context, string) ([]net.IP, error) { return []net.IP{net.ParseIP("127.0.0.1")}, nil }
	f.allow = func(ip net.IP) bool { return ip.IsLoopback() }
	f.port = srv.Listener.Addr().(*net.TCPAddr).Port
	pages, err := f.FetchSite(context.Background(), "https://example.com/")
	if err != nil {
		t.Fatal(err)
	}
	all := ""
	for _, p := range pages {
		all += p.Title + " " + p.Text + "\n"
	}
	for _, want := range []string{"Hand-made bags", "Returns within 30 days.", "Family run since 1999."} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q in %s", want, all)
		}
	}
	if strings.Contains(all, "var x") || strings.Contains(all, "other.example") {
		t.Errorf("script text or off-site page read: %s", all)
	}
	if len(pages) > MaxSitePages {
		t.Errorf("read %d pages, cap is %d", len(pages), MaxSitePages)
	}
}

func docx(t *testing.T, body string) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, _ := z.Create("word/document.xml")
	w.Write([]byte(`<?xml version="1.0"?><w:document xmlns:w="x"><w:body>` + body + `</w:body></w:document>`))
	z.Close()
	return b.Bytes()
}

func TestExtractDocx(t *testing.T) {
	got, err := ExtractText("docs/returns.docx", docx(t, `<w:p><w:r><w:t>Returns</w:t></w:r></w:p><w:p><w:r><w:t xml:space="preserve">Within 30 </w:t></w:r><w:r><w:t>days &amp; unworn.</w:t></w:r></w:p>`))
	if err != nil {
		t.Fatal(err)
	}
	if got != "Returns\nWithin 30 days & unworn." {
		t.Errorf("got %q", got)
	}
	if txt, _ := ExtractText("docs/faq.md", []byte("# FAQ\nShip in 2 days")); txt != "# FAQ\nShip in 2 days" {
		t.Errorf("md: %q", txt)
	}
	if _, err := ExtractText("docs/x.exe", []byte("MZ")); err == nil {
		t.Error("read an unsupported file")
	}
}
