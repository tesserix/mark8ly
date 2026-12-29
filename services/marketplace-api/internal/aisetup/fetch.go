package aisetup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

// Old-site fetch limits (spec guards): https only, public IPs only, 5 pages,
// 1 MB per page, 10 s in total, text only.
const (
	MaxSitePages    = 5
	MaxPageBytes    = 1 << 20
	SiteFetchBudget = 10 * time.Second
	maxPageText     = 20_000
)

// ErrBlockedAddress: the site is not on a public address (or not https).
var ErrBlockedAddress = errors.New("aisetup: that address cannot be read")

// Page is the readable text of one page of the seller's old site.
type Page struct {
	URL   string `json:"url"`
	Title string `json:"title"`
	Text  string `json:"text"`
}

// Fetcher reads a few pages of the seller's current site. Every connection,
// including after a redirect, dials only an address it checked after DNS, so
// a hostname cannot rebind to a private address between check and connect.
type Fetcher struct {
	client  *http.Client
	resolve func(ctx context.Context, host string) ([]net.IP, error)
	allow   func(net.IP) bool
	port    int // tests only: dial this port instead of 443
}

func NewFetcher() *Fetcher {
	f := &Fetcher{allow: publicIP}
	f.resolve = func(ctx context.Context, host string) ([]net.IP, error) {
		addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		ips := make([]net.IP, 0, len(addrs))
		for _, a := range addrs {
			ips = append(ips, a.IP)
		}
		return ips, err
	}
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	tr := &http.Transport{
		Proxy: nil, // never through an environment proxy: the check must be on the real destination
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, _, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			ip, err := f.vet(ctx, host)
			if err != nil {
				return nil, err
			}
			port := "443"
			if f.port != 0 {
				port = strconv.Itoa(f.port)
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		},
		TLSHandshakeTimeout:    5 * time.Second,
		ResponseHeaderTimeout:  5 * time.Second,
		MaxResponseHeaderBytes: 64 << 10,
	}
	f.client = &http.Client{
		Transport: tr,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errors.New("too many redirects")
			}
			return checkURL(req.URL)
		},
	}
	return f
}

// vet resolves host and returns its first address, refusing if any address is not allowed.
func (f *Fetcher) vet(ctx context.Context, host string) (net.IP, error) {
	var ips []net.IP
	if ip := net.ParseIP(host); ip != nil {
		ips = []net.IP{ip}
	} else {
		var err error
		if ips, err = f.resolve(ctx, host); err != nil {
			return nil, err
		}
	}
	if len(ips) == 0 {
		return nil, ErrBlockedAddress
	}
	for _, ip := range ips {
		if !f.allow(ip) {
			return nil, ErrBlockedAddress
		}
	}
	return ips[0], nil
}

var blockedNets = func() []*net.IPNet {
	var out []*net.IPNet
	for _, c := range []string{"100.64.0.0/10", "192.0.0.0/24", "198.18.0.0/15", "64:ff9b::/96", "64:ff9b:1::/48", "2001::/32", "2002::/16", "2001:db8::/32"} {
		_, n, _ := net.ParseCIDR(c)
		out = append(out, n)
	}
	return out
}()

func publicIP(ip net.IP) bool {
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() || ip.IsUnspecified() || ip.IsInterfaceLocalMulticast() {
		return false
	}
	if v4 := ip.To4(); v4 != nil && v4[0] == 0 {
		return false
	}
	for _, n := range blockedNets {
		if n.Contains(ip) {
			return false
		}
	}
	return true
}

func checkURL(u *url.URL) error {
	if u.Scheme != "https" || u.Host == "" || u.User != nil || (u.Port() != "" && u.Port() != "443") {
		return ErrBlockedAddress
	}
	return nil
}

// Paths worth reading for pages and SEO, besides the home page.
var siteKeywords = []string{"about", "return", "refund", "shipping", "delivery", "faq", "help", "policy", "policies"}

// FetchSite reads the home page and up to four same-site pages about the business and its policies.
func (f *Fetcher) FetchSite(ctx context.Context, raw string) ([]Page, error) {
	home, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, ErrBlockedAddress
	}
	if err := checkURL(home); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, SiteFetchBudget)
	defer cancel()
	first, links, err := f.page(ctx, home)
	if err != nil {
		return nil, err
	}
	pages := []Page{first}
	seen := map[string]bool{home.String(): true}
	for _, l := range links {
		if len(pages) >= MaxSitePages || ctx.Err() != nil {
			break
		}
		u, err := home.Parse(l)
		if err != nil || u.Host != home.Host || checkURL(u) != nil {
			continue
		}
		u.Fragment, u.RawQuery = "", ""
		path := strings.ToLower(u.Path)
		if seen[u.String()] || !containsAny(path, siteKeywords) {
			continue
		}
		seen[u.String()] = true
		if p, _, err := f.page(ctx, u); err == nil && p.Text != "" {
			pages = append(pages, p)
		}
	}
	return pages, nil
}

func containsAny(s string, words []string) bool {
	for _, w := range words {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

func (f *Fetcher) page(ctx context.Context, u *url.URL) (Page, []string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return Page{}, nil, err
	}
	req.Header.Set("User-Agent", "Mark8ly-Setup/1.0 (+https://mark8ly.com)")
	req.Header.Set("Accept", "text/html,text/plain")
	res, err := f.client.Do(req)
	if err != nil {
		return Page{}, nil, err
	}
	defer func() { _ = res.Body.Close() }()
	ct := strings.ToLower(res.Header.Get("Content-Type"))
	if res.StatusCode != http.StatusOK || !(strings.HasPrefix(ct, "text/html") || strings.HasPrefix(ct, "text/plain")) {
		return Page{}, nil, fmt.Errorf("aisetup: %s: status %d, %s", u.Path, res.StatusCode, ct)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, MaxPageBytes))
	if err != nil {
		return Page{}, nil, err
	}
	if strings.HasPrefix(ct, "text/plain") {
		return Page{URL: u.String(), Text: clip(string(body))}, nil, nil
	}
	title, text, links := readHTML(string(body))
	return Page{URL: u.String(), Title: title, Text: text}, links, nil
}

// readHTML returns the title, visible text and link targets of an HTML page.
func readHTML(doc string) (title, text string, links []string) {
	z := html.NewTokenizer(strings.NewReader(doc))
	var b strings.Builder
	skip, inTitle := 0, false
	for {
		switch z.Next() {
		case html.ErrorToken:
			return strings.TrimSpace(title), clip(b.String()), links
		case html.StartTagToken, html.SelfClosingTagToken:
			name, hasAttr := z.TagName()
			switch string(name) {
			case "script", "style", "noscript", "svg", "template":
				skip++
			case "title":
				inTitle = true
			case "a":
				for hasAttr {
					var k, v []byte
					k, v, hasAttr = z.TagAttr()
					if string(k) == "href" {
						links = append(links, string(v))
					}
				}
			case "p", "br", "div", "li", "h1", "h2", "h3", "h4", "tr", "section":
				b.WriteString("\n")
			}
		case html.EndTagToken:
			name, _ := z.TagName()
			switch string(name) {
			case "script", "style", "noscript", "svg", "template":
				if skip > 0 {
					skip--
				}
			case "title":
				inTitle = false
			}
		case html.TextToken:
			if skip > 0 {
				continue
			}
			t := strings.Join(strings.Fields(string(z.Text())), " ")
			if t == "" {
				continue
			}
			if inTitle {
				title += t
				continue
			}
			b.WriteString(t + " ")
		}
	}
}

func clip(s string) string {
	lines := strings.Split(s, "\n")
	out := lines[:0]
	for _, l := range lines {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	s = strings.Join(out, "\n")
	if r := []rune(s); len(r) > maxPageText {
		s = string(r[:maxPageText])
	}
	return s
}
