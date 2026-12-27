package aisetup

import (
	"archive/zip"
	"bytes"
	"compress/zlib"
	"encoding/xml"
	"fmt"
	"io"
	"path"
	"regexp"
	"strings"
	"unicode/utf8"
)

const maxDocText = 30_000

// ExtractText returns the plain text of a policy document (.docx, .txt, .md, or .pdf best effort).
func ExtractText(name string, data []byte) (string, error) {
	var text string
	switch strings.ToLower(path.Ext(name)) {
	case ".txt", ".md":
		if !utf8.Valid(data) {
			return "", fmt.Errorf("aisetup: %s is not UTF-8 text", path.Base(name))
		}
		text = string(data)
	case ".docx":
		t, err := docxText(data)
		if err != nil {
			return "", fmt.Errorf("aisetup: could not read %s", path.Base(name))
		}
		text = t
	case ".pdf":
		text = pdfText(data)
		if strings.TrimSpace(text) == "" {
			return "", fmt.Errorf("aisetup: no text found in %s (a scan?)", path.Base(name))
		}
	default:
		return "", fmt.Errorf("aisetup: %s is not a document we can read", path.Base(name))
	}
	text = strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
	if r := []rune(text); len(r) > maxDocText {
		text = string(r[:maxDocText])
	}
	return text, nil
}

func docxText(data []byte) (string, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", err
	}
	for _, f := range zr.File {
		if f.Name != "word/document.xml" {
			continue
		}
		if f.UncompressedSize64 > 20<<20 {
			return "", fmt.Errorf("document too large")
		}
		rc, err := f.Open()
		if err != nil {
			return "", err
		}
		defer func() { _ = rc.Close() }()
		dec := xml.NewDecoder(io.LimitReader(rc, 20<<20))
		var b strings.Builder
		var para strings.Builder
		inText := false
		for {
			tok, err := dec.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				return "", err
			}
			switch t := tok.(type) {
			case xml.StartElement:
				inText = t.Name.Local == "t"
				if t.Name.Local == "tab" {
					para.WriteString("\t")
				}
			case xml.EndElement:
				if t.Name.Local == "t" {
					inText = false
				}
				if t.Name.Local == "p" {
					if s := strings.TrimSpace(para.String()); s != "" {
						if b.Len() > 0 {
							b.WriteString("\n")
						}
						b.WriteString(s)
					}
					para.Reset()
				}
			case xml.CharData:
				if inText {
					para.Write(t)
				}
			}
		}
		return b.String(), nil
	}
	return "", fmt.Errorf("no document body")
}

var (
	pdfStream = regexp.MustCompile(`(?s)stream\r?\n(.*?)\r?\nendstream`)
	pdfShow   = regexp.MustCompile(`(?s)\((.*?[^\\])\)\s*(?:Tj|'|")|\[(.*?)\]\s*TJ`)
	pdfInArr  = regexp.MustCompile(`\((.*?[^\\])\)`)
)

// pdfText pulls literal strings from text-showing operators, inflating Flate streams.
// shortcut: no font encodings or CID fonts; most exported policy PDFs work, scans and some designs will not. Use a PDF library if sellers need more.
func pdfText(data []byte) string {
	var b strings.Builder
	for _, m := range pdfStream.FindAllSubmatch(data, 200) {
		content := m[1]
		if zr, err := zlib.NewReader(bytes.NewReader(content)); err == nil {
			if inflated, err := io.ReadAll(io.LimitReader(zr, 10<<20)); err == nil {
				content = inflated
			}
		}
		for _, s := range pdfShow.FindAllSubmatch(content, -1) {
			if len(s[1]) > 0 {
				b.WriteString(pdfUnescape(s[1]))
			} else {
				for _, part := range pdfInArr.FindAllSubmatch(s[2], -1) {
					b.WriteString(pdfUnescape(part[1]))
				}
			}
			b.WriteString(" ")
		}
		b.WriteString("\n")
	}
	out := b.String()
	if !utf8.ValidString(out) {
		out = strings.ToValidUTF8(out, "")
	}
	return out
}

func pdfUnescape(s []byte) string {
	r := strings.NewReplacer(`\(`, "(", `\)`, ")", `\\`, `\`, `\n`, "\n", `\r`, "", `\t`, " ")
	return r.Replace(string(s))
}
