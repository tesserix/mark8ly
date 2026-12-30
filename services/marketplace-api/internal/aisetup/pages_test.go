package aisetup

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/mark8ly/marketplace-api/internal/assistedonboarding"
	"github.com/mark8ly/onboard"
)

func TestDraftLengthsEnforced(t *testing.T) {
	long := strings.Repeat("word ", 60)
	out := `{"pages":[` +
		`{"slug":"returns","title":"Returns","body":"## Returns\n**30 days**, unworn."},` +
		`{"slug":"shipping","title":"` + long + `","body":"Ships in [your dispatch time]."},` +
		`{"slug":"careers","title":"Jobs","body":"We are hiring"},` +
		`{"slug":"faq","title":"FAQ","body":""}],` +
		`"store_seo":{"title":"` + long + `","description":"` + long + `"},"notes":[]}`
	seo := `{"products":[{"code":"tee","seo_title":"` + long + `","seo_description":"` + long + `"},{"code":"ghost","seo_title":"x","seo_description":"y"}]}`
	policies := `{"pages":[{"slug":"privacy","title":"Privacy","body":"We keep [what you collect]."},{"slug":"about","title":"Again","body":"Not asked for"}],"store_seo":{"title":"","description":""},"notes":[]}`
	ai := &fakeAI{answers: []string{out, policies, seo}}
	plan := &onboard.Plan{Products: []onboard.Product{{Code: "tee", Title: "Tee", Variants: []onboard.Variant{{SKU: "T", Price: "1"}}}}}
	d, err := Draft(context.Background(), ai, DraftInput{Store: Store{Name: "Acme", Country: "AU", Currency: "AUD"}, Plan: plan, Contact: ContactInfo{Email: "hi@acme.example"}})
	if err != nil {
		t.Fatal(err)
	}
	slugs := []string{}
	for _, p := range d.Pages {
		slugs = append(slugs, p.Slug)
		if utf8.RuneCountInString(p.Title) > 60 {
			t.Errorf("%s title too long: %d", p.Slug, utf8.RuneCountInString(p.Title))
		}
		if p.Status != assistedonboarding.PageDraft {
			t.Errorf("%s starts as %q, want draft", p.Slug, p.Status)
		}
	}
	if strings.Join(slugs, ",") != "returns,shipping,privacy,contact" {
		t.Errorf("pages %v: unknown slugs, empty bodies and pages from the wrong call dropped, contact added", slugs)
	}
	// Two page calls, so each answer fits the gateway's 4096 output tokens.
	if !strings.Contains(ai.prompts[0], "Write only these pages: about, shipping, returns, faq") ||
		!strings.Contains(ai.prompts[1], "Write only these pages: privacy, terms") {
		t.Errorf("page calls not split: %q / %q", ai.prompts[0][:40], ai.prompts[1][:40])
	}
	if strings.ContainsAny(d.Pages[0].Body, "#*") {
		t.Errorf("returns is plain text (the storefront shows it as text): %q", d.Pages[0].Body)
	}
	if c := d.Pages[len(d.Pages)-1]; c.Source != "store" || !strings.Contains(c.Body, "hi@acme.example") {
		t.Errorf("contact is built from store details: %+v", c)
	}
	if n := utf8.RuneCountInString(d.StoreSEO.Title); n > 60 {
		t.Errorf("store SEO title %d", n)
	}
	if n := utf8.RuneCountInString(d.StoreSEO.Description); n > 155 {
		t.Errorf("store SEO description %d", n)
	}
	if s, ok := d.ProductSEO["tee"]; !ok || utf8.RuneCountInString(s.Title) > 60 || utf8.RuneCountInString(s.Description) > 155 {
		t.Errorf("product SEO %+v", d.ProductSEO)
	}
	if _, ok := d.ProductSEO["ghost"]; ok {
		t.Error("kept SEO for a product that is not in the plan")
	}
	if !strings.Contains(ai.prompts[0], "Australian Consumer Law") {
		t.Error("country notes not given to the drafter")
	}
}

// pagesStore is a fake shop for ApplyPages: it has a returns policy and an "about" page already.
type pagesStore struct {
	branding map[string]any
	pages    map[string]string // slug -> id
	calls    []string
}

func (s *pagesStore) Call(_ context.Context, method, rel string, payload any) (json.RawMessage, error) {
	body, _ := json.Marshal(payload)
	s.calls = append(s.calls, method+" "+rel+" "+string(body))
	switch {
	case method == "GET" && rel == "branding":
		b, _ := json.Marshal(map[string]any{"data": s.branding})
		return b, nil
	case method == "GET" && strings.HasPrefix(rel, "pages"):
		rows := []map[string]string{}
		for slug, id := range s.pages {
			rows = append(rows, map[string]string{"id": id, "slug": slug, "title": "Our story"})
		}
		b, _ := json.Marshal(map[string]any{"data": rows})
		return b, nil
	case method == "GET" && strings.HasPrefix(rel, "products"):
		return json.RawMessage(`{"data":[{"id":"p1","handle":"tee"},{"id":"p2","handle":"mug","seo_title":"Theirs"}]}`), nil
	}
	return json.RawMessage(`{"data":{"id":"new"}}`), nil
}
func (s *pagesStore) UploadProductImage(context.Context, string, string, []byte, string, int) error {
	return nil
}
func (s *pagesStore) UploadBrandingAsset(context.Context, string, string, []byte, string) (string, error) {
	return "", nil
}

func TestApplyPagesKeepsExisting(t *testing.T) {
	s := &pagesStore{branding: map[string]any{"return_policy": "Our own policy", "footer_sections": []any{}}, pages: map[string]string{"about": "a1"}}
	st := &assistedonboarding.PagesState{
		Pages: []assistedonboarding.PageDraftItem{
			{Slug: "returns", Title: "Returns", Body: "AI returns", Status: "approved", Exists: true},
			{Slug: "about", Title: "About", Body: "AI about", Status: "approved", Exists: true},
			{Slug: "shipping", Title: "Shipping", Body: "AI shipping", Status: "approved"},
			{Slug: "faq", Title: "FAQ", Body: "AI faq", Status: "skipped"},
		},
		StoreSEO:   assistedonboarding.SEODraft{Title: "Acme", Description: "Bags"},
		ProductSEO: map[string]assistedonboarding.SEODraft{"tee": {Title: "Tee", Description: "Soft"}, "mug": {Title: "Mug", Description: "Big"}},
	}
	steps := applyPages(context.Background(), s, st)
	if len(steps) != 2 || steps[0].Step != "pages" || steps[1].Step != "seo" {
		t.Fatalf("want a pages step and a separate seo step, got %+v", steps)
	}
	step := steps[0]
	all := strings.Join(s.calls, "\n")
	if strings.Contains(all, "AI returns") || strings.Contains(all, "AI about") {
		t.Errorf("overwrote the seller's own policy or page:\n%s", all)
	}
	if strings.Contains(all, "AI faq") {
		t.Errorf("applied a skipped page:\n%s", all)
	}
	if !strings.Contains(all, `POST pages {"body":"AI shipping"`) {
		t.Errorf("did not create the new page:\n%s", all)
	}
	if !strings.Contains(all, `"page_slug":"shipping"`) || strings.Contains(all, `"page_slug":"faq"`) {
		t.Errorf("footer should link created pages only:\n%s", all)
	}
	if !strings.Contains(all, "PATCH products/p1") || strings.Contains(all, "PATCH products/p2") {
		t.Errorf("product SEO only where the seller has none:\n%s", all)
	}
	if step.Created != 1 || step.Existing != 2 || steps[1].Created != 1 {
		t.Errorf("steps %+v: want 1 page created, 2 kept, 1 product SEO", steps)
	}
	if !strings.Contains(all, `{"label":"Our story","kind":"page","page_slug":"about"}`) {
		t.Errorf("a kept page is linked under its own title:\n%s", all)
	}

	// Replace overwrites.
	st.Pages[0].Replace, st.Pages[1].Replace = true, true
	s.calls = nil
	applyPages(context.Background(), s, st)
	all = strings.Join(s.calls, "\n")
	if !strings.Contains(all, "AI returns") || !strings.Contains(all, "PATCH pages/a1") {
		t.Errorf("Replace did not overwrite:\n%s", all)
	}
}

func TestMergePageEdits(t *testing.T) {
	cur := &assistedonboarding.PagesState{Pages: []assistedonboarding.PageDraftItem{
		{Slug: "returns", Title: "Returns", Body: "AI", Status: "draft", Exists: true, Source: "ai"},
		{Slug: "faq", Title: "FAQ", Body: "AI faq", Status: "draft", Source: "ai"},
	}}
	got, err := mergePages(cur, []assistedonboarding.PageDraftItem{
		{Slug: "returns", Title: "Our returns", Body: "Edited", Status: "approved", Replace: true, Exists: false, Source: "store"},
		{Slug: "faq", Status: "skipped"},
	})
	if err != nil {
		t.Fatal(err)
	}
	r := got.Pages[0]
	if r.Body != "Edited" || r.Title != "Our returns" || r.Status != "approved" || !r.Replace || !r.Exists || r.Source != "ai" {
		t.Errorf("returns merged wrong: %+v (Exists and Source are the server's)", r)
	}
	if got.Pages[1].Status != "skipped" || got.Pages[1].Body != "AI faq" {
		t.Errorf("faq: %+v", got.Pages[1])
	}
	for _, bad := range [][]assistedonboarding.PageDraftItem{
		{{Slug: "careers", Status: "approved", Title: "x", Body: "y"}},
		{{Slug: "faq", Status: "published"}},
		{{Slug: "faq", Status: "approved", Title: "x", Body: strings.Repeat("a", 20_001)}},
		{{Slug: "faq", Status: "approved", Title: "x", Body: "  "}},
	} {
		if _, err := mergePages(cur, bad); err == nil {
			t.Errorf("accepted %+v", bad[0].Slug+"/"+bad[0].Status)
		}
	}
}

// A draft's [placeholders] must be filled before it can go live: approving one, or creating
// with one approved, is refused. Markdown links and checkboxes are not placeholders.
func TestApprovedPageNeedsPlaceholdersFilled(t *testing.T) {
	cur := &assistedonboarding.PagesState{Pages: []assistedonboarding.PageDraftItem{
		{Slug: "returns", Title: "Returns", Body: "Email [email address] to start a return.", Status: "draft", Source: "ai"},
	}}
	_, err := mergePages(cur, []assistedonboarding.PageDraftItem{{Slug: "returns", Status: "approved"}})
	if err == nil || !strings.Contains(err.Error(), "[email address]") {
		t.Fatalf("approving with a placeholder: err = %v, want it to name [email address]", err)
	}
	if _, err := mergePages(cur, []assistedonboarding.PageDraftItem{{Slug: "returns", Status: "skipped"}}); err != nil {
		t.Errorf("skipping is always allowed: %v", err)
	}
	if _, err := mergePages(cur, []assistedonboarding.PageDraftItem{{Slug: "returns", Status: "draft", Title: "Returns", Body: "Still [email address]"}}); err != nil {
		t.Errorf("saving a draft is always allowed: %v", err)
	}
	for _, ok := range []string{
		"Email help@example.com to start a return.",
		"See our [shipping page](/pages/shipping).",
		"- [ ] tick me\n- [x] done",
	} {
		if _, err := mergePages(cur, []assistedonboarding.PageDraftItem{{Slug: "returns", Status: "approved", Title: "Returns", Body: ok}}); err != nil {
			t.Errorf("%q refused: %v", ok, err)
		}
	}
	st := &assistedonboarding.PagesState{Pages: []assistedonboarding.PageDraftItem{{Slug: "terms", Title: "Terms", Body: "Write to [contact information].", Status: "approved"}}}
	if got := unfilledPages(st); len(got) != 1 || !strings.Contains(got[0], "Terms") {
		t.Errorf("unfilledPages = %v", got)
	}
}

// The model leaves the product count as a blank even though the data has it; we fill it.
func TestFillKnownBlanks(t *testing.T) {
	plan := &onboard.Plan{Products: make([]onboard.Product, 100), Categories: make([]onboard.Category, 5)}
	for in, want := range map[string]string{
		"Shop [Number of categories] ranges, [category count] in all, [total number of categories].": "Shop 5 ranges, 5 in all, 5.",
		"We offer [number of products] products.":                                                    "We offer 100 products.",
		"Over [Number of Products] items, [product count] in all, [total number of products]!":       "Over 100 items, 100 in all, 100!",
		"Returns within [number of days for returns].":                                               "Returns within [number of days for returns].",
	} {
		if got := fillKnownBlanks(in, plan); got != want {
			t.Errorf("fillKnownBlanks(%q) = %q, want %q", in, got, want)
		}
	}
	if got := fillKnownBlanks("[number of products]", nil); got != "[number of products]" {
		t.Errorf("no plan: got %q", got)
	}
	// No categories in the file: the blank stays for the owner rather than saying 0.
	if got := fillKnownBlanks("[number of categories]", &onboard.Plan{Products: make([]onboard.Product, 1)}); got != "[number of categories]" {
		t.Errorf("no categories: got %q", got)
	}
}

// A ticked page with blanks left is saved unpublished, so Create need not wait for it; the return
// policy has no draft state, so one with blanks is left out.
func TestApplyPagesSavesBlankPagesAsDrafts(t *testing.T) {
	s := &pagesStore{branding: map[string]any{"footer_sections": []any{}}, pages: map[string]string{"about": "a1"}}
	st := &assistedonboarding.PagesState{Pages: []assistedonboarding.PageDraftItem{
		{Slug: "shipping", Title: "Shipping", Body: "Arrives in [delivery time] days", Status: "draft"},
		{Slug: "about", Title: "About", Body: "We are [shop story]", Status: "draft", Exists: true},
		{Slug: "returns", Title: "Returns", Body: "Return within [number of days]", Status: "draft"},
	}}
	steps := applyPages(context.Background(), s, st)
	all := strings.Join(s.calls, "\n")
	if !strings.Contains(all, `POST pages {"body":"Arrives in [delivery time] days","published":false`) {
		t.Errorf("a new page with blanks should be saved unpublished:\n%s", all)
	}
	if strings.Contains(all, "shop story") || strings.Contains(all, "number of days") {
		t.Errorf("a draft must not overwrite a kept page or set the return policy:\n%s", all)
	}
	if strings.Contains(all, `"page_slug":"shipping"`) {
		t.Errorf("an unpublished draft must not be linked in the footer:\n%s", all)
	}
	if steps[0].Created != 0 || steps[0].Existing != 1 {
		t.Errorf("drafts are not counted as added: %+v", steps[0])
	}
}
