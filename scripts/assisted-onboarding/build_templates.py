#!/usr/bin/env python3
"""Builds the assisted-onboarding workbooks (blank template and filled example).

Run with openpyxl available:  python3 build_templates.py <output-dir>
The outputs are committed under apps/admin/public/templates/assisted-onboarding/.
"""
import sys
from pathlib import Path

from openpyxl import Workbook
from openpyxl.comments import Comment
from openpyxl.styles import Alignment, Border, Font, PatternFill, Side
from openpyxl.utils import get_column_letter
from openpyxl.worksheet.datavalidation import DataValidation

VERSION = "2026-12"
ROWS = 500  # validated rows per sheet

INK = "1F2937"
HEAD = PatternFill("solid", fgColor="1F3D2B")
REQ = PatternFill("solid", fgColor="FFF4CC")
OPT = PatternFill("solid", fgColor="F3F4F6")
SAMPLE = PatternFill("solid", fgColor="E8F3EC")
THIN = Side(style="thin", color="D1D5DB")
BOX = Border(left=THIN, right=THIN, top=THIN, bottom=THIN)

# (header, required, width, help)
CATEGORIES = [
    ("Category code *", True, 18, "Short lowercase code: letters, digits and dashes, e.g. shirts. Used to link products to this category."),
    ("Category name *", True, 26, "What shoppers see, e.g. Shirts."),
    ("Parent category code", False, 20, "Leave blank for a top-level category. Otherwise pick the parent from the list."),
    ("Description", False, 40, "Optional short description."),
    ("Image file name", False, 22, "Optional. File name of the category image, e.g. shirts.jpg, placed in the images/categories folder."),
]
PRODUCTS = [
    ("Product code *", True, 18, "Short lowercase code for the product, e.g. blue-shirt. Repeat it on every row (variant) of the same product."),
    ("Product title *", True, 28, "Repeat on every row of the same product."),
    ("Description", False, 40, "Repeat on every row of the same product."),
    ("Category *", True, 20, "Pick from the list. The list comes from the Categories tab."),
    ("Status *", True, 12, "active = on sale, draft = hidden."),
    ("Brand / vendor", False, 18, "Optional."),
    ("Tags", False, 20, "Optional. Separate with semicolons, e.g. summer;linen."),
    ("Option 1 name", False, 14, "e.g. Size. Leave blank if the product has no variants."),
    ("Option 1 value", False, 14, "e.g. M."),
    ("Option 2 name", False, 14, "e.g. Colour. Optional."),
    ("Option 2 value", False, 14, "e.g. Blue."),
    ("SKU *", True, 16, "A unique stock code for this variant. Every row needs its own SKU."),
    ("Price *", True, 11, "Selling price, numbers only, no currency symbol."),
    ("Compare-at price", False, 15, "Optional. Original price shown struck through."),
    ("Cost per item", False, 13, "Optional. What it costs you. Never shown to shoppers."),
    ("Weight (grams)", False, 14, "Optional, whole number."),
    ("Barcode", False, 16, "Optional."),
]
WAREHOUSES = [
    ("Warehouse name *", True, 24, "Any name you will recognise, e.g. Main warehouse."),
    ("Address line 1 *", True, 28, "Where you ship from."),
    ("Address line 2", False, 22, "Optional."),
    ("City *", True, 16, ""),
    ("State / region", False, 14, ""),
    ("Postcode *", True, 11, ""),
    ("Country code *", True, 14, "Two letters, e.g. AU, IN, US."),
    ("Contact name", False, 18, "Optional."),
    ("Contact phone", False, 18, "Optional."),
]
STOCK = [
    ("SKU *", True, 18, "Pick from the list. The list comes from the Products tab."),
    ("Warehouse *", True, 24, "Pick from the list. The list comes from the Warehouses tab."),
    ("Quantity on hand *", True, 18, "Whole number, 0 or more."),
]
DISCOUNTS = [
    ("Discount code *", True, 18, "What shoppers type at checkout, e.g. WELCOME10."),
    ("Type *", True, 16, "percentage or fixed amount."),
    ("Value *", True, 10, "10 means 10% or 10 off, depending on Type."),
    ("Applies to *", True, 18, "everything, one category or one product."),
    ("Category or product code", False, 22, "Only if Applies to is category or product. Type the code."),
    ("Minimum purchase", False, 16, "Optional."),
    ("Starts on", False, 12, "Optional date, e.g. 2027-01-01."),
    ("Ends on", False, 12, "Optional date."),
    ("Usage limit", False, 12, "Optional. Total times it can be used."),
]

SHEETS = [
    ("Categories", CATEGORIES),
    ("Products", PRODUCTS),
    ("Warehouses", WAREHOUSES),
    ("Stock", STOCK),
    ("Discounts", DISCOUNTS),
]

EXAMPLE = {
    "Categories": [
        ["shirts", "Shirts", "", "Everyday shirts", "shirts.jpg"],
        ["linen-shirts", "Linen shirts", "shirts", "Light, breathable linen", "linen-shirts.jpg"],
        ["accessories", "Accessories", "", "Belts, scarves and more", ""],
    ],
    "Products": [
        ["blue-shirt", "Blue linen shirt", "Soft linen shirt in sky blue", "linen-shirts", "active", "Acme Apparel", "summer;linen", "Size", "M", "", "", "BS-M", 59.00, 79.00, 22.50, 300, ""],
        ["blue-shirt", "Blue linen shirt", "Soft linen shirt in sky blue", "linen-shirts", "active", "Acme Apparel", "summer;linen", "Size", "L", "", "", "BS-L", 59.00, 79.00, 22.50, 320, ""],
        ["white-shirt", "White cotton shirt", "Classic white shirt", "shirts", "active", "Acme Apparel", "classic", "Size", "M", "Colour", "White", "WS-M-WHT", 49.00, "", 18.00, 280, ""],
        ["white-shirt", "White cotton shirt", "Classic white shirt", "shirts", "active", "Acme Apparel", "classic", "Size", "L", "Colour", "White", "WS-L-WHT", 49.00, "", 18.00, 300, ""],
        ["leather-belt", "Leather belt", "Full-grain leather belt", "accessories", "active", "Acme Apparel", "", "", "", "", "", "LB-001", 35.00, "", 12.00, 150, "9300000000017"],
    ],
    "Warehouses": [
        ["Main warehouse", "12 Example St", "", "Melbourne", "VIC", "3000", "AU", "Alex Smith", "+61400000000"],
        ["Returns store", "4 Sample Rd", "Unit 2", "Sydney", "NSW", "2000", "AU", "", ""],
    ],
    "Stock": [
        ["BS-M", "Main warehouse", 40],
        ["BS-L", "Main warehouse", 25],
        ["WS-M-WHT", "Main warehouse", 60],
        ["WS-L-WHT", "Main warehouse", 55],
        ["LB-001", "Main warehouse", 80],
        ["LB-001", "Returns store", 10],
    ],
    "Discounts": [
        ["WELCOME10", "percentage", 10, "everything", "", 0, "2027-01-01", "2027-03-31", 500],
        ["SHIRTS5", "fixed amount", 5, "category", "shirts", 40, "", "", ""],
    ],
}

GUIDE = [
    ("How to use this workbook", None),
    ("1", "Fill the five tabs in order: Categories, Products, Warehouses, Stock, Discounts (optional)."),
    ("2", "Yellow headers (marked *) are required. Grey headers are optional. Hover a header for help."),
    ("3", "Where a cell has a small arrow, pick from the list. The lists come from your other tabs, so a typo cannot break a link."),
    ("4", "Products: one row per variant. If a product has sizes or colours, add a row for each and repeat the product details. A product with no variants is a single row."),
    ("5", "Do not rename tabs or change header names. Delete the sample row if there is one, but keep the header row."),
    ("6", "Save the file and upload it on the Assisted setup page, together with your images folder."),
    ("Images folder", None),
    ("", "images/products/<product code>/1.jpg, 2.jpg ...   one folder per product, the first image is the main photo"),
    ("", "images/categories/<image file name>   for example images/categories/shirts.jpg"),
    ("", "images/brand/logo.png   your logo; images/storefront/hero-1.jpg   banner or hero pictures"),
    ("", "jpg, png, webp or gif, up to 15 MB each. No SVG."),
    ("Do not include", None),
    ("", "Payment or bank details, card numbers, passwords or API keys. You set up payments and shipping yourself."),
    ("What happens to your files", None),
    ("", "While your request is open, only the Mark8ly pre-sales and support team can download them, to set up your store."),
    ("", "When setup is marked complete, their access ends automatically."),
    ("", "Your files are kept for 30 days after completion, then archived for 30 more days, then permanently deleted."),
    ("", "A draft you never send is deleted after 30 days of inactivity."),
    ("", "You can send one request per store. After that, contact Support."),
]


def style_sheet(ws, spec, rows, sample):
    for i, (head, required, width, help_text) in enumerate(spec, start=1):
        c = ws.cell(row=1, column=i, value=head)
        c.font = Font(bold=True, color="FFFFFF" if required else INK)
        c.fill = HEAD if required else OPT
        c.alignment = Alignment(wrap_text=True, vertical="center")
        c.border = BOX
        if help_text:
            c.comment = Comment(help_text, "Mark8ly")
            c.comment.width, c.comment.height = 280, 90
        ws.column_dimensions[get_column_letter(i)].width = width
    ws.row_dimensions[1].height = 34
    ws.freeze_panes = "A2"
    for r, values in enumerate(rows, start=2):
        for i, v in enumerate(values, start=1):
            c = ws.cell(row=r, column=i, value=v)
            c.border = BOX
            if sample:
                c.fill = SAMPLE
    for r in range(len(rows) + 2, ROWS + 2):
        for i in range(1, len(spec) + 1):
            ws.cell(row=r, column=i).border = BOX


def add_list(ws, ref_formula_or_list, cells, allow_blank=True):
    if isinstance(ref_formula_or_list, list):
        formula = '"' + ",".join(ref_formula_or_list) + '"'
    else:
        formula = ref_formula_or_list
    dv = DataValidation(type="list", formula1=formula, allow_blank=allow_blank, showErrorMessage=True,
                        errorTitle="Pick from the list", error="Choose a value from the drop-down list.")
    ws.add_data_validation(dv)
    dv.add(cells)


def add_number(ws, cells, whole=False):
    dv = DataValidation(type="whole" if whole else "decimal", operator="greaterThanOrEqual", formula1="0",
                        allow_blank=True, showErrorMessage=True, errorTitle="Number needed",
                        error="Enter a number of 0 or more.")
    ws.add_data_validation(dv)
    dv.add(cells)


def build(path: Path, example: bool):
    wb = Workbook()
    guide = wb.active
    guide.title = "Start here"
    guide.sheet_view.showGridLines = False
    guide.column_dimensions["A"].width = 18
    guide.column_dimensions["B"].width = 110
    title = guide.cell(row=1, column=1, value="Mark8ly assisted setup " + ("— EXAMPLE (do not upload)" if example else "workbook"))
    title.font = Font(bold=True, size=16, color="1F3D2B" if not example else "B42318")
    guide.cell(row=2, column=1, value=f"Template version {VERSION}").font = Font(color="6B7280")
    if example:
        guide.cell(row=3, column=1, value="This is a filled-in sample so you can see what a finished workbook looks like. Download the blank template to fill in your own.").font = Font(bold=True, color="B42318")
    row = 5
    for a, b in GUIDE:
        if b is None:
            c = guide.cell(row=row, column=1, value=a)
            c.font = Font(bold=True, size=12, color="1F3D2B")
            row += 1
            continue
        guide.cell(row=row, column=1, value=a).font = Font(bold=True)
        c = guide.cell(row=row, column=2, value=b)
        c.alignment = Alignment(wrap_text=True, vertical="top")
        row += 1

    sheets = {}
    for name, spec in SHEETS:
        ws = wb.create_sheet(name)
        rows = EXAMPLE[name] if example else []
        style_sheet(ws, spec, rows, example)
        sheets[name] = ws

    c, p, w, s, d = (sheets[n] for n in ("Categories", "Products", "Warehouses", "Stock", "Discounts"))
    last = ROWS + 1
    add_list(c, f"=$A$2:$A${last}", f"C2:C{last}")
    add_list(p, f"=Categories!$A$2:$A${last}", f"D2:D{last}", allow_blank=False)
    add_list(p, ["active", "draft"], f"E2:E{last}", allow_blank=False)
    add_number(p, f"M2:O{last}")
    add_number(p, f"P2:P{last}", whole=True)
    add_list(s, f"=Products!$L$2:$L${last}", f"A2:A{last}", allow_blank=False)
    add_list(s, f"=Warehouses!$A$2:$A${last}", f"B2:B{last}", allow_blank=False)
    add_number(s, f"C2:C{last}", whole=True)
    add_list(d, ["percentage", "fixed amount"], f"B2:B{last}", allow_blank=False)
    add_list(d, ["everything", "category", "product"], f"D2:D{last}", allow_blank=False)
    add_number(d, f"C2:C{last}")
    add_number(d, f"F2:F{last}")
    add_number(d, f"I2:I{last}", whole=True)

    path.parent.mkdir(parents=True, exist_ok=True)
    wb.save(path)


if __name__ == "__main__":
    out = Path(sys.argv[1])
    build(out / "mark8ly-onboarding-template.xlsx", example=False)
    build(out / "mark8ly-onboarding-example.xlsx", example=True)
    print("built", out)
