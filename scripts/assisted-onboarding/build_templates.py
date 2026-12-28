#!/usr/bin/env python3
"""Builds the assisted-onboarding workbooks (blank template and filled example).

Run with openpyxl available:  python3 build_templates.py <output-dir>
The outputs are committed under apps/admin/public/templates/assisted-onboarding/.
"""
import json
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
    ("Contact phone *", True, 18, "With country code, e.g. +61 400 000 000. Carriers need it."),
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

POLICIES = [
    ("Policy *", True, 20, "Pick from the list. Today a store has one policy: its return policy."),
    ("Policy text *", True, 110, "Plain text, no HTML, up to 8,000 characters. Shown on your storefront at /policies/returns and linked from the footer."),
]
POLICY_MAX = 8000

FONTS = ["source-serif-4", "playfair-display", "lora", "inter", "source-sans-3", "dm-sans"]
LAYOUTS = ["classic-shop", "editorial", "minimal", "hero-focus"]
AI_POLICIES = ["allow", "deny", "training-only-denied"]

# (group, setting, field, kind, help, example); kind is text:<max>, hex, yesno, url, file or list:<name>.
STOREFRONT = [
    ("Identity", "Logo file", "logo_url", "file", "File under images/brand/, e.g. brand/logo.png. png, jpg, webp or svg.", "brand/logo.png"),
    ("Identity", "Favicon file", "favicon_url", "file", "Small square icon under images/brand/, e.g. brand/favicon.png.", "brand/favicon.png"),
    ("Identity", "Tagline", "tagline", "text:200", "One short line under your store name. Up to 200 characters.", "Linen shirts, made to last"),
    ("Identity", "Support email", "support_email", "text:255", "Where customers write to you. Shown on the storefront.", ""),
    ("Announcement bar", "Show the announcement bar", "announcement_active", "yesno", "yes or no.", "yes"),
    ("Announcement bar", "Announcement text", "announcement_text", "text:300", "Up to 300 characters.", "Free shipping on orders over $100"),
    ("Announcement bar", "Announcement link", "announcement_link", "url", "Optional. Starts with https:// or /.", "/collections/shirts"),
    ("Announcement bar", "Announcement colour", "announcement_bg", "hex", "Optional colour as #RRGGBB.", "#1F3D2B"),
    ("Theme", "Page background colour", "color_background", "hex", "Colour as #RRGGBB.", "#FAF8F4"),
    ("Theme", "Text colour", "color_text", "hex", "Colour as #RRGGBB. Keep it readable against the background.", "#1F2937"),
    ("Theme", "Accent colour", "color_accent", "hex", "Colour as #RRGGBB.", "#2F6B4F"),
    ("Theme", "Button colour", "color_button_bg", "hex", "Colour as #RRGGBB.", "#1F3D2B"),
    ("Theme", "Button text colour", "color_button_text", "hex", "Colour as #RRGGBB.", "#FFFFFF"),
    ("Theme", "Heading font", "heading_font", "list:fonts", "Pick from the list.", "playfair-display"),
    ("Theme", "Body font", "body_font", "list:fonts", "Pick from the list.", "inter"),
    ("Theme", "Layout", "layout_variant", "list:layouts", "Pick from the list.", "editorial"),
    ("Homepage hero banner", "Show the hero banner", "hero.enabled", "yesno", "yes or no.", "yes"),
    ("Homepage hero banner", "Hero image file", "hero.image_url", "file", "File under images/storefront/, e.g. storefront/hero-1.jpg. jpg, png or webp, no SVG.", "storefront/hero-1.jpg"),
    ("Homepage hero banner", "Small heading above the title", "hero.eyebrow", "text:80", "Up to 80 characters.", "New season"),
    ("Homepage hero banner", "Hero title", "hero.heading", "text:200", "Up to 200 characters.", "Linen that lasts the summer"),
    ("Homepage hero banner", "Hero subtitle", "hero.subheading", "text:400", "Up to 400 characters.", "Soft, breathable shirts in sky blue and white."),
    ("Homepage hero banner", "Main button label", "hero.cta_label", "text:60", "Up to 60 characters.", "Shop shirts"),
    ("Homepage hero banner", "Main button link", "hero.cta_url", "url", "Starts with https:// or /.", "/collections/shirts"),
    ("Homepage hero banner", "Second button label", "hero.cta_secondary_label", "text:60", "Optional. Up to 60 characters.", "Our story"),
    ("Homepage hero banner", "Second button link", "hero.cta_secondary_url", "url", "Optional. Starts with https:// or /.", "/pages/about"),
    ("Homepage hero banner", "Side image file", "hero.aside_image_url", "file", "Optional picture beside the hero, e.g. storefront/hero-aside.jpg.", ""),
    ("Homepage hero banner", "Side image description", "hero.aside_image_alt", "text:200", "Describe the side image for screen readers.", ""),
    ("Footer", "Footer tagline", "footer_tagline", "text:300", "Up to 300 characters.", "Made in small batches in Melbourne."),
    ("Footer", "Copyright line", "footer_copyright", "text:200", "Up to 200 characters.", "© 2027 Acme Apparel"),
    ("Footer", "Instagram link", "social_instagram", "url", "Full https:// link.", "https://instagram.com/acmeapparel"),
    ("Footer", "Facebook link", "social_facebook", "url", "Full https:// link.", ""),
    ("Footer", "X (Twitter) link", "social_twitter", "url", "Full https:// link.", ""),
    ("Footer", "TikTok link", "social_tiktok", "url", "Full https:// link.", ""),
    ("Footer", "YouTube link", "social_youtube", "url", "Full https:// link.", ""),
    ("Search and sharing", "Page title pattern", "seo_title_template", "text:200", "Use %s where the page name goes, e.g. %s | Acme Apparel.", "%s | Acme Apparel"),
    ("Search and sharing", "Default description", "seo_default_description", "text:300", "Shown in search results. Up to 300 characters.", "Linen and cotton shirts, made to last."),
    ("Search and sharing", "Twitter / X handle", "seo_twitter_handle", "text:50", "Like @acmeapparel.", ""),
    ("Search and sharing", "AI crawlers", "seo_ai_policy", "list:ai", "allow, deny, or training-only-denied.", "allow"),
]
STOREFRONT_SPEC = [
    ("Group", False, 22, "Which part of Settings, Themes this belongs to."),
    ("Setting", False, 34, "What the setting is called."),
    ("Your value *", True, 48, "Type or pick your value. Leave it empty to skip a setting."),
    ("Help", False, 60, "Limits and format."),
    ("Field name", False, 26, "Used by Mark8ly's tools to apply the value. Do not change."),
]
STOREFRONT_NOT_COVERED = "Homepage content blocks, footer link columns, extra pages, custom CSS, SEO code snippets and the image watermark are not in this workbook; ask the team if you need them."

SHEETS = [
    ("Categories", CATEGORIES),
    ("Products", PRODUCTS),
    ("Warehouses", WAREHOUSES),
    ("Stock", STOCK),
    ("Discounts", DISCOUNTS),
    ("Policies", POLICIES),
]

RETURN_EXAMPLE = (
    "Returns are accepted within 30 days of delivery for items in their original, unworn condition with tags attached.\n\n"
    "To start a return, email support@yourstore.com with your order number and the items you are returning. "
    "We will send a prepaid return label within 2 business days.\n\n"
    "Refunds are issued to the original payment method within 5 to 7 business days of receiving your return. "
    "Sale items and gift cards are final sale and cannot be returned."
)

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
        ["Returns store", "4 Sample Rd", "Unit 2", "Sydney", "NSW", "2000", "AU", "", "+61290000000"],
    ],
    "Stock": [
        ["BS-M", "Main warehouse", 40],
        ["BS-L", "Main warehouse", 25],
        ["WS-M-WHT", "Main warehouse", 60],
        ["WS-L-WHT", "Main warehouse", 55],
        ["LB-001", "Main warehouse", 80],
        ["LB-001", "Returns store", 10],
    ],
    "Policies": [["Return policy", RETURN_EXAMPLE]],
    "Discounts": [
        ["WELCOME10", "percentage", 10, "everything", "", 0, "2027-01-01", "2027-03-31", 500],
        ["SHIRTS5", "fixed amount", 5, "category", "shirts", 40, "", "", ""],
    ],
}

GUIDE = [
    ("How to use this workbook", None),
    ("1", "Fill the tabs in order: Categories, Products, Warehouses and Stock. Discounts, Policies and Storefront are optional."),
    ("2", "Yellow headers (marked *) are required. Grey headers are optional. Hover a header for help."),
    ("3", "Where a cell has a small arrow, pick from the list. The lists come from your other tabs, so a typo cannot break a link."),
    ("4", "Products: one row per variant. If a product has sizes or colours, add a row for each and repeat the product details. A product with no variants is a single row."),
    ("5", "Policies (optional): write your return policy in the Policies tab and we will publish it on your storefront. Skip the tab if you prefer to do it yourself later in Settings, Themes, Policies."),
    ("6", "Storefront (optional): the look of your store, as in Settings, Themes: logo, colours, fonts, hero banner, announcement bar, footer and search settings. Fill only the rows you want. Logo, favicon and hero images are file names under your images folder."),
    ("7", "Do not rename tabs or change header names. Delete the sample row if there is one, but keep the header row."),
    ("8", "Save the file and upload it on the Assisted setup page, together with your images folder."),
    ("Images folder", None),
    ("", "images/products/<product code>/1.jpg, 2.jpg ...   one folder per product, the first image is the main photo"),
    ("", "images/categories/<image file name>   for example images/categories/shirts.jpg"),
    ("", "images/brand/logo.png and images/brand/favicon.png   your logo and icon; images/storefront/hero-1.jpg   hero banner (and hero-aside.jpg for a side picture)"),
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

    c, p, w, s, d, pol = (sheets[n] for n in ("Categories", "Products", "Warehouses", "Stock", "Discounts", "Policies"))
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

    add_list(pol, ["Return policy"], f"A2:A{last}", allow_blank=False)
    text_len = DataValidation(type="textLength", operator="lessThanOrEqual", formula1=str(POLICY_MAX), allow_blank=True,
                              showErrorMessage=True, errorTitle="Too long", error=f"A policy can be up to {POLICY_MAX:,} characters.")
    pol.add_data_validation(text_len)
    text_len.add(f"B2:B{last}")
    for r in range(2, 6):
        pol.cell(row=r, column=2).alignment = Alignment(wrap_text=True, vertical="top")
        pol.cell(row=r, column=1).alignment = Alignment(vertical="top")
    pol.row_dimensions[2].height = 150

    sf = wb.create_sheet("Storefront")
    style_sheet(sf, STOREFRONT_SPEC, [], False)
    for r, (group, label, field, kind, help_text, sample) in enumerate(STOREFRONT, start=2):
        for col, v in enumerate((group, label, sample if example else "", help_text, field), start=1):
            cell = sf.cell(row=r, column=col, value=v)
            cell.border = BOX
            cell.alignment = Alignment(wrap_text=True, vertical="top")
            if col in (1, 2, 4, 5):
                cell.fill = OPT
            elif example and v != "":
                cell.fill = SAMPLE
        target = f"C{r}"
        if kind.startswith("list:"):
            add_list(sf, {"fonts": FONTS, "layouts": LAYOUTS, "ai": AI_POLICIES}[kind[5:]], target)
        elif kind == "yesno":
            add_list(sf, ["yes", "no"], target)
        elif kind == "hex":
            dv = DataValidation(type="custom", formula1=f'OR(C{r}="",AND(LEN(C{r})=7,LEFT(C{r},1)="#"))', allow_blank=True,
                                showErrorMessage=True, errorTitle="Colour", error="Use a colour like #1F3D2B.")
            sf.add_data_validation(dv)
            dv.add(target)
        elif kind.startswith("text:"):
            dv = DataValidation(type="textLength", operator="lessThanOrEqual", formula1=kind[5:], allow_blank=True,
                                showErrorMessage=True, errorTitle="Too long", error=f"Up to {kind[5:]} characters.")
            sf.add_data_validation(dv)
            dv.add(target)
    note_row = len(STOREFRONT) + 3
    sf.cell(row=note_row, column=1, value=STOREFRONT_NOT_COVERED).font = Font(italic=True, color="6B7280")

    path.parent.mkdir(parents=True, exist_ok=True)
    wb.save(path)


# AI setup's starter sheet: one sheet, plain headers. The AI reads any layout, so no codes or validation.
SIMPLE = [
    ("Product", 26), ("Category", 16), ("Size or colour", 16), ("Price", 10), ("Stock", 8), ("Description", 44),
]
SIMPLE_ROWS = [
    ("Linen shirt", "Shirts", "S", 59.00, 4, "Washed linen, relaxed fit"),
    ("Linen shirt", "Shirts", "M", 59.00, 6, ""),
    ("Canvas tote", "Bags", "", 25.00, 12, "Heavy cotton canvas"),
]
SIMPLE_NOTE = ("One row per size or colour. Prices in your store's currency. Leave a cell blank if you don't know; "
               "we ask before anything is added. Replace these example rows with your own.")


def build_simple(path):
    wb = Workbook()
    ws = wb.active
    ws.title = "Products"
    for c, (h, w) in enumerate(SIMPLE, 1):
        cell = ws.cell(row=1, column=c, value=h)
        cell.font, cell.fill, cell.border = Font(bold=True, color="FFFFFF"), HEAD, BOX
        ws.column_dimensions[get_column_letter(c)].width = w
    for r, row in enumerate(SIMPLE_ROWS, 2):
        for c, v in enumerate(row, 1):
            cell = ws.cell(row=r, column=c, value=v)
            cell.border = BOX
            if c == 4:
                cell.number_format = "0.00"
    ws.freeze_panes = "A2"
    # A comment, not a row: a note row would be read as a product if the seller leaves it in.
    ws["A1"].comment = Comment(SIMPLE_NOTE, "Mark8ly", width=320, height=110)
    path.parent.mkdir(parents=True, exist_ok=True)
    wb.save(path)


API = {
    "Categories": "POST categories",
    "Products": "POST products (one product per Product code, one variant per row)",
    "Warehouses": "POST warehouses",
    "Stock": "per-variant stock at a warehouse",
    "Discounts": "POST coupons",
    "Policies": "PUT branding (return_policy)",
    "Storefront": "PUT branding; images via POST branding/upload-url (kind logo|favicon|hero|aside)",
}


def manifest():
    sheets = {}
    for name, spec in SHEETS:
        sheets[name] = {"api": API[name], "columns": [{"header": h, "required": r, "help": t} for h, r, _, t in spec]}
    sheets["Storefront"] = {
        "api": API["Storefront"],
        "columns": ["Group", "Setting", "Your value", "Help", "Field name"],
        "settings": [{"group": g, "setting": l, "field": f, "kind": k, "help": h} for g, l, f, k, h, _ in STOREFRONT],
        "dotted_fields": "hero.* fields are nested under homepage_content.hero",
        "not_covered": STOREFRONT_NOT_COVERED,
    }
    return {"version": VERSION, "sheets": sheets}


if __name__ == "__main__":
    out = Path(sys.argv[1])
    build(out / "mark8ly-onboarding-template.xlsx", example=False)
    build(out / "mark8ly-onboarding-example.xlsx", example=True)
    build_simple(out / "mark8ly-simple-sheet.xlsx")
    (out / "workbook-fields.json").write_text(json.dumps(manifest(), indent=2) + "\n")
    print("built", out)
