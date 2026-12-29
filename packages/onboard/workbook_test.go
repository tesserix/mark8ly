package onboard

import (
	"archive/zip"
	"bytes"
	"fmt"
	"strings"
	"testing"
)

// bombWorkbook builds an .xlsx whose workbook.xml lists `tabs` tabs, all pointing at one sheet of `rows` rows.
func bombWorkbook(t *testing.T, tabs, rows int) *bytes.Reader {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	put := func(name, body string) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	var sheets strings.Builder
	for i := 0; i < tabs; i++ {
		fmt.Fprintf(&sheets, `<sheet name="T%d" r:id="rId1" xmlns:r="x"/>`, i)
	}
	put("xl/workbook.xml", `<workbook><sheets>`+strings.ReplaceAll(sheets.String(), `r:id`, `id`)+`</sheets></workbook>`)
	put("xl/_rels/workbook.xml.rels", `<Relationships><Relationship Id="rId1" Target="worksheets/sheet1.xml"/></Relationships>`)
	var data strings.Builder
	data.WriteString(`<worksheet><sheetData>`)
	for r := 1; r <= rows; r++ {
		fmt.Fprintf(&data, `<row r="%d"><c r="A%d" t="inlineStr"><is><t>x</t></is></c><c r="B%d"><v>1</v></c></row>`, r, r, r)
	}
	data.WriteString(`</sheetData></worksheet>`)
	put("xl/worksheets/sheet1.xml", data.String())
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return bytes.NewReader(buf.Bytes())
}

// A crafted workbook must not make the worker parse the same sheet hundreds of times.
func TestOpenWorkbookRefusesTooManyTabs(t *testing.T) {
	r := bombWorkbook(t, 500, 10)
	if _, err := OpenWorkbook(r, r.Size()); err == nil {
		t.Fatal("500 tabs accepted")
	}
	r = bombWorkbook(t, 3, 10)
	wb, err := OpenWorkbook(r, r.Size())
	if err != nil || len(wb.order) != 3 {
		t.Fatalf("3 tabs: %v %v", err, wb)
	}
}

// Cells across the whole workbook are capped, so a huge sheet cannot exhaust memory.
func TestOpenWorkbookRefusesTooManyCells(t *testing.T) {
	r := bombWorkbook(t, 20, 60000) // 20 tabs × 60k rows × 2 cells = 2.4M cells
	if _, err := OpenWorkbook(r, r.Size()); err == nil {
		t.Fatal("2.4M cells accepted")
	}
}
