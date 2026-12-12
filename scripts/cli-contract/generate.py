#!/usr/bin/env python3
"""Generate discoverable CLI input fields from the backend's Go wire DTOs."""
import json
import pathlib
import re
import sys
import subprocess

root = pathlib.Path(__file__).resolve().parents[2]
source = root / 'services/marketplace-api/internal/handlers/admin'
types = {}
paths = list(source.glob('*.go')) + [root / 'services/marketplace-api/internal/branding/models.go', root / 'services/marketplace-api/internal/delivery/service.go', root / 'services/marketplace-api/internal/platform/store/handler.go']
for path in sorted(paths):
    if path.name.endswith('_test.go'):
        continue
    text = path.read_text()
    for match in re.finditer(r'^type (\w+) struct \{\n(.*?)^\}', text, re.M | re.S):
        fields = []
        for field in re.finditer(r'^\s*(\w+)\s+([^`\n]+)`([^`]+)`', match[2], re.M):
            tag = re.search(r'(?:json|form):"([^",]+)', field[3])
            if not tag or tag[1] == '-' or (match[1] == 'updateStoreRequest' and tag[1] == 'uid'):
                continue
            validation = re.search(r'binding:"([^"]+)"', field[3])
            rule = validation[1] if validation else ''
            fields.append(dict(name=tag[1], type=field[2].strip(), required='required' in rule.split(','), validation=rule))
        types[match[1]] = dict(source=str(path.relative_to(root)) + ':' + str(text[:match.start()].count('\n') + 1), fields=fields)

# The delivery handler keeps these small transport structs inside its methods.
delivery_text = (source / 'delivery_settings.go').read_text()
for method, name in [('SetMode', 'CLIDeliveryMode'), ('PutOptions', 'CLIDeliveryOptions')]:
    match = re.search(r'^func \([^)]*\) ' + method + r'\(.*?var body struct \{\n(.*?)\n\t\}', delivery_text, re.S | re.M)
    if not match:
        sys.exit('Cannot find delivery wire body: ' + method)
    fields = []
    for field in re.finditer(r'^\s*(\w+)\s+([^`\n]+)`([^`]+)`', match[1], re.M):
        tag = re.search(r'json:"([^",]+)', field[3])
        if tag:
            fields.append(dict(name=tag[1], type=field[2].strip(), required=True, validation='validated by delivery service'))
    types[name] = dict(source='services/marketplace-api/internal/handlers/admin/delivery_settings.go:' + str(delivery_text[:match.start()].count('\n') + 1), fields=fields)

inputs = {
    ('PATCH', 'general'): 'updateStoreRequest',
    ('PUT', 'settings/delivery/mode'): 'CLIDeliveryMode',
    ('PUT', 'settings/delivery/options'): 'CLIDeliveryOptions',
    ('POST', 'settings/delivery/couriers'): 'CourierInput',
    ('PATCH', 'settings/delivery/couriers/:id'): 'CourierInput',
    ('POST', 'branding/upload-url'): 'BrandingUploadURLRequest',
    ('POST', 'categories'): 'CreateCategoryRequest', ('PATCH', 'categories/:id'): 'UpdateCategoryRequest',
    ('POST', 'products'): 'CreateProductRequest', ('PATCH', 'products/:id'): 'UpdateProductRequest',
    ('PATCH', 'products/:id/variants/:variantId'): 'UpdateVariantRequest',
    ('POST', 'products/:id/media/upload-url'): 'UploadURLRequest', ('POST', 'products/:id/media'): 'CreateMediaRequest',
    ('PATCH', 'products/:id/media/:mediaId'): 'UpdateMediaWireRequest', ('PUT', 'branding'): 'UpdateBrandingRequest',
    ('POST', 'pages'): 'CreatePageRequest', ('PATCH', 'pages/:id'): 'UpdatePageRequest',
    ('POST', 'warehouses'): 'WarehouseWriteRequest', ('PATCH', 'warehouses/:id'): 'WarehouseWriteRequest',
    ('PUT', 'settings/payments/:provider'): 'paymentUpsertRequest', ('PUT', 'settings/shipping/:provider'): 'shippingUpsertRequest',
}
registry_path = root / 'cli/internal/command/operations.json'
registry = json.loads(registry_path.read_text())
routes = json.loads(subprocess.check_output(['go', 'run', 'scripts/cli-contract/routes.go'], cwd=root, env={**__import__('os').environ, 'GOWORK': 'off'}))
normal = lambda path: re.sub(r':(?:courierId|shipmentId|jobId|fieldId|optionId)', ':id', path)
by_key = {(op['method'], op['path']): op for op in registry}
for route in routes:
    key = (route['method'], normal(route['path']))
    if key not in by_key:
        op = dict(method=key[0], path=key[1], description=route['handler'], scope='read' if key[0] == 'GET' else 'manage')
        registry.append(op)
        by_key[key] = op
    op = by_key[key]
    op['source'] = route['source']
    if route.get('query'):
        query = route['query']
        if route.get('query_fields'):
            existing = types.get(query, {}).get('fields', [])
            names = {field['name'] for field in existing}
            types[query] = dict(source=route['source'], fields=existing + [field for field in route['query_fields'] if field['name'] not in names])
        if query in types:
            op['query'] = query
    if route.get('input'):
        name = route['input']
        if name == 'delivery.CourierInput':
            name = 'CourierInput'
        if route.get('fields'):
            types[name] = dict(source=route['source'], fields=route['fields'])
        if name in types:
            inputs[key] = name

needed = set(inputs.values()) | {op['query'] for op in registry if op.get('query')}
for op in registry:
    key = (op['method'], op['path'])
    if key in inputs:
        op['input'] = inputs[key]
    if key == ('GET', 'products'):
        op['query'] = 'ListProductsQuery'
        needed.add('ListProductsQuery')
# Include referenced nested wire types, without domain/database DTOs.
while True:
    expanded = needed | {ref for name in needed for field in types[name]['fields'] for ref in re.findall(r'\b[A-Z]\w+', field['type']) if ref in types}
    if expanded == needed:
        break
    needed = expanded
schemas = {name: types[name] for name in sorted(needed)}
outputs = {registry_path: json.dumps(registry, indent=2) + '\n', root / 'cli/internal/command/input-schemas.json': json.dumps(schemas, indent=2) + '\n'}
for path, text in outputs.items():
    if '--check' in sys.argv:
        if not path.exists() or path.read_text() != text:
            sys.exit('CLI contract is stale: run python3 scripts/cli-contract/generate.py')
    else:
        path.write_text(text)
print('CLI input contract matches backend DTOs (' + str(len(schemas)) + ' types).')
