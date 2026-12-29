package onboard

import (
	"archive/zip"
	"encoding/xml"
	"io"
	"path"
	"strconv"
	"strings"
)

const (
	maxWorkbookBytes = 25 << 20
	maxPartBytes     = 64 << 20
	// A crafted workbook can list many tabs over one huge sheet; cap the work per workbook.
	maxSheets = 20
	maxCells  = 2_000_000
)

// workbook is a read-only view of an .xlsx: sheet name to rows of text cells.
type Workbook struct {
	order  []string
	sheets map[string][][]string
}

func readPart(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	data, err := io.ReadAll(io.LimitReader(rc, maxPartBytes+1))
	if err != nil || len(data) > maxPartBytes {
		return nil, &Error{Code: "invalid_workbook", Message: "workbook part is unreadable or too large"}
	}
	return data, nil
}

// OpenWorkbook reads an .xlsx of the given size (at most 25 MB).
func OpenWorkbook(r io.ReaderAt, size int64) (*Workbook, error) {
	if size > maxWorkbookBytes {
		return nil, &Error{Code: "invalid_workbook", Message: "workbook is larger than 25 MB"}
	}
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, &Error{Code: "invalid_workbook", Message: "this is not a valid .xlsx workbook"}
	}
	return openZip(zr)
}

func openZip(zr *zip.Reader) (*Workbook, error) {
	parts := map[string]*zip.File{}
	for _, f := range zr.File {
		parts[f.Name] = f
	}
	get := func(name string) ([]byte, error) {
		f, ok := parts[name]
		if !ok {
			return nil, &Error{Code: "invalid_workbook", Message: "this is not a valid .xlsx workbook"}
		}
		return readPart(f)
	}

	var shared []string
	if raw, err := get("xl/sharedStrings.xml"); err == nil {
		var sst struct {
			Items []struct {
				T string `xml:"t"`
				R []struct {
					T string `xml:"t"`
				} `xml:"r"`
			} `xml:"si"`
		}
		if xml.Unmarshal(raw, &sst) != nil {
			return nil, &Error{Code: "invalid_workbook", Message: "cannot read workbook strings"}
		}
		for _, si := range sst.Items {
			text := si.T
			for _, r := range si.R {
				text += r.T
			}
			shared = append(shared, text)
		}
	}

	rawBook, err := get("xl/workbook.xml")
	if err != nil {
		return nil, err
	}
	var book struct {
		Sheets []struct {
			Name string `xml:"name,attr"`
			ID   string `xml:"id,attr"`
		} `xml:"sheets>sheet"`
	}
	if xml.Unmarshal(rawBook, &book) != nil {
		return nil, &Error{Code: "invalid_workbook", Message: "cannot read workbook tabs"}
	}
	rawRels, err := get("xl/_rels/workbook.xml.rels")
	if err != nil {
		return nil, err
	}
	var rels struct {
		Items []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	if xml.Unmarshal(rawRels, &rels) != nil {
		return nil, &Error{Code: "invalid_workbook", Message: "cannot read workbook links"}
	}
	target := map[string]string{}
	for _, r := range rels.Items {
		t := strings.TrimPrefix(r.Target, "/")
		if !strings.HasPrefix(t, "xl/") {
			t = path.Join("xl", t)
		}
		target[r.ID] = t
	}

	if len(book.Sheets) > maxSheets {
		return nil, &Error{Code: "invalid_workbook", Message: "workbook has more than 20 tabs"}
	}
	wb := &Workbook{sheets: map[string][][]string{}}
	cells := 0
	parsed := map[string][][]string{} // tabs pointing at one sheet part are parsed once
	for _, s := range book.Sheets {
		rows, seen := parsed[target[s.ID]]
		if !seen {
			raw, err := get(target[s.ID])
			if err != nil {
				return nil, err
			}
			if rows, err = parseSheet(raw, shared); err != nil {
				return nil, err
			}
			parsed[target[s.ID]] = rows
		}
		for _, r := range rows {
			cells += len(r)
		}
		if cells > maxCells {
			return nil, &Error{Code: "invalid_workbook", Message: "workbook has too many cells"}
		}
		wb.order = append(wb.order, s.Name)
		wb.sheets[s.Name] = rows
	}
	return wb, nil
}

func parseSheet(raw []byte, shared []string) ([][]string, error) {
	var sheet struct {
		Rows []struct {
			N     int `xml:"r,attr"`
			Cells []struct {
				Ref    string `xml:"r,attr"`
				Type   string `xml:"t,attr"`
				Value  string `xml:"v"`
				Inline struct {
					T string `xml:"t"`
					R []struct {
						T string `xml:"t"`
					} `xml:"r"`
				} `xml:"is"`
			} `xml:"c"`
		} `xml:"sheetData>row"`
	}
	if xml.Unmarshal(raw, &sheet) != nil {
		return nil, &Error{Code: "invalid_workbook", Message: "cannot read a workbook tab"}
	}
	var rows [][]string
	for _, r := range sheet.Rows {
		if r.N < 1 || r.N > 100000 {
			continue
		}
		for len(rows) < r.N {
			rows = append(rows, nil)
		}
		var cells []string
		for _, c := range r.Cells {
			col := columnIndex(c.Ref)
			if col < 0 || col > 200 {
				continue
			}
			for len(cells) <= col {
				cells = append(cells, "")
			}
			cells[col] = cellText(c.Type, c.Value, c.Inline.T, c.Inline.R, shared)
		}
		rows[r.N-1] = cells
	}
	return rows, nil
}

func cellText(kind, value, inline string, runs []struct {
	T string `xml:"t"`
}, shared []string) string {
	switch kind {
	case "s":
		if i, err := strconv.Atoi(strings.TrimSpace(value)); err == nil && i >= 0 && i < len(shared) {
			return strings.TrimSpace(shared[i])
		}
		return ""
	case "inlineStr":
		for _, r := range runs {
			inline += r.T
		}
		return strings.TrimSpace(inline)
	case "b":
		if value == "1" {
			return "TRUE"
		}
		return "FALSE"
	case "str", "e":
		return strings.TrimSpace(value)
	default:
		v := strings.TrimSpace(value)
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return strconv.FormatFloat(f, 'f', -1, 64)
		}
		return v
	}
}

func columnIndex(ref string) int {
	n := 0
	i := 0
	for ; i < len(ref) && ref[i] >= 'A' && ref[i] <= 'Z'; i++ {
		n = n*26 + int(ref[i]-'A'+1)
	}
	if i == 0 {
		return -1
	}
	return n - 1
}
