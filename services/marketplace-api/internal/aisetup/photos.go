package aisetup

import (
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/mark8ly/onboard"
)

var (
	nonSlug     = regexp.MustCompile(`[^a-z0-9]+`)
	trailingNum = regexp.MustCompile(`^(.*?)[\s_\-]*\(?(\d+)\)?$`)
	photoExt    = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".webp": true}
)

func slug(s string) string {
	return strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(s), "-"), "-")
}

// MatchPhotos matches uploaded photos (paths under images/) to products by folder
// or file name against the product code, title or a SKU. Photos are never sent
// to AI. It returns the photos per product code, in display order, and the
// photos it could not match.
func MatchPhotos(paths []string, p onboard.Plan) (map[string][]string, []string) {
	keys := map[string]string{} // slug → product code
	for _, pr := range p.Products {
		for _, k := range []string{pr.Code, slug(pr.Title)} {
			if k != "" {
				keys[k] = pr.Code
			}
		}
		for _, v := range pr.Variants {
			if k := slug(v.SKU); k != "" {
				keys[k] = pr.Code
			}
		}
	}
	byLen := make([]string, 0, len(keys))
	for k := range keys {
		byLen = append(byLen, k)
	}
	sort.Slice(byLen, func(i, j int) bool {
		return len(byLen[i]) > len(byLen[j]) || (len(byLen[i]) == len(byLen[j]) && byLen[i] < byLen[j])
	})

	type photo struct {
		path string
		n    int
	}
	matched := map[string][]photo{}
	var unmatched []string
	for _, p := range paths {
		if !strings.HasPrefix(p, "images/") || !photoExt[strings.ToLower(path.Ext(p))] {
			continue
		}
		stem := strings.TrimSuffix(path.Base(p), path.Ext(p))
		n, base := 1<<30, stem
		if m := trailingNum.FindStringSubmatch(stem); m != nil {
			n, _ = strconv.Atoi(m[2])
			base = m[1]
		}
		var cands []string
		if dir := path.Dir(p); dir != "images" {
			cands = append(cands, slug(path.Base(dir)))
		}
		cands = append(cands, slug(stem), slug(base))
		code := ""
		for _, c := range cands {
			if code = keys[c]; code != "" {
				break
			}
		}
		if code == "" {
			for _, k := range byLen { // blue-shirt-back.jpg belongs to blue-shirt
				if strings.HasPrefix(slug(stem), k+"-") {
					code = keys[k]
					break
				}
			}
		}
		if code == "" {
			unmatched = append(unmatched, p)
			continue
		}
		matched[code] = append(matched[code], photo{p, n})
	}
	out := map[string][]string{}
	for code, ph := range matched {
		sort.SliceStable(ph, func(i, j int) bool { return ph[i].n < ph[j].n || (ph[i].n == ph[j].n && ph[i].path < ph[j].path) })
		for _, x := range ph {
			out[code] = append(out[code], x.path)
		}
	}
	return out, unmatched
}
