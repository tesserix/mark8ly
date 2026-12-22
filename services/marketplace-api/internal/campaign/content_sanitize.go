package campaign

import "github.com/microcosm-cc/bluemonday"

// contentPolicy keeps the editor's rich text (headings, lists, links,
// images) and drops scripts and event handlers. Campaign bodies are
// rendered as HTML, unlike product descriptions, which are plain text.
var contentPolicy = bluemonday.UGCPolicy()

func sanitizeContent(in string) string { return contentPolicy.Sanitize(in) }
