#!/usr/bin/env python3
"""Populate the explicitly named development demo store using only the CLI."""
import argparse
import json
import pathlib
import secrets
import subprocess
import sys
import urllib.request

root = pathlib.Path(__file__).resolve().parents[2]
fixtures = root / 'cli/examples/new-demo-store'
parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument('--cli', type=pathlib.Path, default=root / 'cli/bin/mark8ly')
parser.add_argument('--images', type=pathlib.Path, default=pathlib.Path('/tmp/mark8ly-cli-demo-images'))
parser.add_argument('--apply', action='store_true', help='Apply dummy data to new-demo-store in development')
args = parser.parse_args()
cli = str(args.cli.resolve())


def run(*command, body=None):
    result = subprocess.run([cli, "--json", *command], input=json.dumps(body) if body is not None else None, capture_output=True, text=True, timeout=100)
    if result.returncode:
        print(json.dumps(dict(command=list(command), exit=result.returncode, error=result.stderr.strip())), flush=True)
        sys.exit(result.returncode)
    data = json.loads(result.stdout)
    print(json.dumps(dict(command=list(command), result='ok')), flush=True)
    return data.get('response', data)


def read(path):
    return run('get', path)


def write(method, path, body):
    return run('request', method, path, '--file', '-', body=body)


def load(name):
    return json.loads((fixtures / (name + '.json')).read_text())


status = run('status')
if status['api_url'] != 'https://admin.dev.mark8ly.com' or status['store']['slug'] != 'new-demo-store':
    sys.exit('Refusing to modify another store or environment. Login to new-demo-store-admin.dev.mark8ly.com first.')
if not args.apply:
    print(json.dumps(dict(store=status['store']['slug'], plan=['general/theme', 'branding/logo/hero', 'warehouse', 'delivery', 'test providers', '2 categories', '3 products with uploaded images', '6 published pages', 'read-back verification'], next='Run again with --apply')))
    sys.exit(0)

# Assets are public sample photographs, not private merchant media.
args.images.mkdir(parents=True, exist_ok=True)
for name, url in load('images').items():
    suffix = '.png' if name == 'logo' else '.jpg'
    file = args.images / (name + suffix)
    if not file.exists():
        with urllib.request.urlopen(url, timeout=30) as response:
            image = response.read(20 * 1024 * 1024 + 1)
        if len(image) > 20 * 1024 * 1024:
            sys.exit('Sample image is too large')
        file.write_bytes(image)

write('PATCH', 'general', load('general'))
write('PUT', 'branding', load('branding'))
branding = read('branding')
for kind, filename, field in [('logo', 'logo.png', 'logo_url'), ('favicon', 'logo.png', 'favicon_url'), ('hero', 'hero.jpg', 'hero_image_url')]:
    if not branding.get(field):
        run('upload', str(args.images / filename), '--kind', kind)

warehouses = read('warehouses')['data']
warehouse = next((w for w in warehouses if w['name'] == 'CLI Demo Warehouse'), None)
if warehouse is None:
    warehouse = write('POST', 'warehouses', load('warehouse'))['data']
# The first warehouse becomes the stock allocation/default pickup location.
write('PUT', 'warehouses/' + warehouse['id'] + '/default', {})
write('PUT', 'settings/delivery/mode', load('delivery-mode'))
settings = read('settings/delivery')
options = load('delivery-options')
for option in options['options']:
    existing = next((o for o in settings['options'] if o['name'] == option['name']), None)
    if existing:
        option['id'] = existing['id']
write('PUT', 'settings/delivery/options', options)
if not any(c['name'] == 'CLI Demo Local Courier' for c in settings['couriers']):
    write('POST', 'settings/delivery/couriers', load('courier'))

providers = read('settings/supported-providers')['data']
if providers['currency_code'] != 'AUD':
    sys.exit('This fixture expects the Australian development store')
# The generated values are deliberately nonfunctional dummy values. Never use this
# fixture to replace a previously configured provider or real merchant credential.
payments = read('settings/payments')['data']
if not any(c['provider'] == 'stripe' for c in payments):
    write('PUT', 'settings/payments/stripe', dict(api_key='dummy-test-' + secrets.token_hex(16), mode='test', is_active=True))
shipping = read('settings/shipping')['data']
if not any(c['provider'] == 'shipengine' for c in shipping):
    write('PUT', 'settings/shipping/shipengine', dict(api_key='dummy-test-' + secrets.token_hex(16), mode='test', is_active=True, handling_fee=0, free_shipping_min=100, default_parcel_weight_grams=500, warehouse_id=warehouse['id']))

categories = read('categories')['data']
category_ids = []
for name in ['category-essentials', 'category-adventures']:
    body = load(name)
    category = next((c for c in categories if c['slug'] == body['slug']), None)
    if category is None:
        category = write('POST', 'categories', body)['data']
    category_ids.append(category['id'])

products = read('products?page_size=100')['data']
product_ids = []
for i, filename in enumerate(['backpack.jpg', 'mug.jpg', 'sneakers.jpg']):
    body = load('product-' + str(i + 1))
    body['category_ids'] = [category_ids[0 if i == 1 else 1]]
    body['primary_category_id'] = body['category_ids'][0]
    product = next((p for p in products if p['handle'] == body['handle']), None)
    if product is None:
        product = write('POST', 'products', body)
    product = read('products/' + product['id'])
    if not product['media']:
        run('upload', str(args.images / filename), '--product', product['id'], '--alt', body['title'], '--position', '0')
    product = read('products/' + product['id'])
    if len(product['media']) < 2:
        detail = ['backpack-detail.jpg', 'mug-detail.jpg', 'sneakers-detail.jpg'][i]
        run('upload', str(args.images / detail), '--product', product['id'], '--alt', body['title'] + ' detail view', '--position', '1')
    if product['status'] != 'active':
        write('PATCH', 'products/' + product['id'], dict(status='active'))
    product_ids.append(product['id'])

pages = read('pages')
page_ids = {}
for path in sorted(fixtures.glob('page-*.json')):
    body = json.loads(path.read_text())
    page = next((p for p in pages if p['slug'] == body['slug']), None)
    if page is None:
        page = write('POST', 'pages', body)
        page = page.get('data', page)
    page_ids[body['slug']] = page['id']

homepage = load('homepage-content')
homepage['homepage_content']['hero']['aside_image_url'] = read('branding')['hero_image_url']
write('PUT', 'branding', homepage)

storefront = load('storefront-settings')
storefront['seo_og_image_url'] = read('branding')['hero_image_url']
write('PUT', 'branding', storefront)

for product_id in product_ids:
    product = read('products/' + product_id)
    assert product['status'] == 'active' and len(product['media']) >= 2, 'Product was not published with an image'
    expected = next(load('product-' + str(i + 1))['variants'][0]['inventory_quantity'] for i in range(3) if load('product-' + str(i + 1))['handle'] == product['handle'])
    assert product['variants'][0]['inventory_quantity'] == expected, 'Product stock did not persist'
assert len(read('pages')) >= 6, 'Pages were not persisted'
assert read('general')['data']['storefront_theme']['layout'] == load('general')['storefront_theme']['layout'], 'Theme did not persist'
branding = read('branding')
assert all(branding.get(k) for k in ['logo_url', 'favicon_url', 'hero_image_url', 'return_policy', 'support_email']), 'Brand configuration did not persist'
assert branding['homepage_content'] == homepage['homepage_content'], 'Homepage content did not persist'
assert branding['footer_sections'] == storefront['footer_sections'], 'Storefront navigation did not persist'
assert branding['seo_og_image_url'] == storefront['seo_og_image_url'], 'Storefront social image did not persist'
assert len(read('settings/delivery')['options']) == 2, 'Delivery options did not persist'
assert any(c['mode'] == 'test' for c in read('settings/payments')['data']), 'Payment test configuration did not persist'
assert any(c['mode'] == 'test' for c in read('settings/shipping')['data']), 'Carrier test configuration did not persist'
print(json.dumps(dict(verified=True, store=status['store']['slug'], products=product_ids, categories=category_ids, pages=page_ids, providers='dummy credentials in test mode; external payment/carrier transactions are not verified', checklist=read('dashboard/setup-progress'))), flush=True)
