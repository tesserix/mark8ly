import sanitizeHtml from "sanitize-html";

// sanitize-html (htmlparser2, no DOM) instead of isomorphic-dompurify:
// the latter pulls in jsdom, which Next.js always loads as an external
// server package, and on Lambda jsdom's ESM-only @exodus/bytes dependency
// failed with ERR_REQUIRE_ESM, crashing every admin page that rendered
// sanitised HTML. sanitize-html is bundled, so nothing is required at
// runtime, and it behaves the same in the browser and on the server.

// Tags permitted in merchant-authored rich text (campaign bodies, help
// articles). Deliberately excludes <script>, <iframe>, <object>, <embed>,
// <form>, <style>, and any tag that can fire JS via attributes.
const ALLOWED_TAGS = [
  "a",
  "b",
  "blockquote",
  "br",
  "code",
  "em",
  "h1",
  "h2",
  "h3",
  "h4",
  "h5",
  "h6",
  "hr",
  "i",
  "img",
  "li",
  "ol",
  "p",
  "pre",
  "s",
  "span",
  "strong",
  "sub",
  "sup",
  "table",
  "tbody",
  "td",
  "th",
  "thead",
  "tr",
  "u",
  "ul",
];

const ALLOWED_ATTR = [
  "href",
  "src",
  "alt",
  "title",
  "id",
  "class",
  "target",
  "rel",
  "width",
  "height",
];

// URL schemes allowed in href/src. Anything else (javascript:, data:,
// vbscript:, ...) is dropped along with the attribute. Relative URLs and
// in-page anchors stay allowed.
const ALLOWED_SCHEMES = ["http", "https", "mailto", "tel"];

// sanitizeRichHtml strips every tag/attribute outside the allowlist and
// blocks javascript:/data: URIs in href/src. Event-handler attributes
// (onerror, onclick, ...) are never in the allowlist, so they are removed.
// The bodies of <script>, <style>, <iframe>, <object>, <embed> and <form>
// are dropped entirely, not kept as text.
export function sanitizeRichHtml(dirty: string): string {
  return sanitizeHtml(dirty, {
    allowedTags: ALLOWED_TAGS,
    allowedAttributes: { "*": ALLOWED_ATTR },
    allowedSchemes: ALLOWED_SCHEMES,
    allowedSchemesAppliedToAttributes: ["href", "src"],
    allowProtocolRelative: true,
    disallowedTagsMode: "discard",
    nonTextTags: ["script", "style", "textarea", "option", "noscript", "iframe", "object", "embed", "form"],
  });
}
