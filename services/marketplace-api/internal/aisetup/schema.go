package aisetup

// Strict JSON schemas for the gateway: every property required, no extras;
// "" or 0 stands for "not in the files".

func obj(props map[string]any) map[string]any {
	req := make([]string, 0, len(props))
	for k := range props {
		req = append(req, k)
	}
	return map[string]any{"type": "object", "properties": props, "required": req, "additionalProperties": false}
}

func arr(item any) map[string]any { return map[string]any{"type": "array", "items": item} }

var (
	str  = map[string]any{"type": "string"}
	intg = map[string]any{"type": "integer"}
)

func strs(names ...string) map[string]any {
	m := map[string]any{}
	for _, n := range names {
		m[n] = str
	}
	return m
}

func with(m map[string]any, kv ...any) map[string]any {
	for i := 0; i < len(kv); i += 2 {
		m[kv[i].(string)] = kv[i+1]
	}
	return m
}

var mapSchema = obj(map[string]any{
	"categories": arr(obj(strs("code", "name", "parent", "description"))),
	"products": arr(obj(with(strs("code", "title", "description", "category", "status"),
		"tags", arr(str),
		"variants", arr(obj(with(strs("sku", "price", "compare_at", "cost", "barcode", "option1_name", "option1_value", "option2_name", "option2_value", "sheet"),
			"weight_grams", intg, "row", intg)))))),
	"warehouses":    arr(obj(strs("name", "line1", "line2", "city", "region", "postcode", "country", "contact", "phone"))),
	"stock":         arr(obj(with(strs("sku", "warehouse", "sheet"), "qty", intg, "row", intg))),
	"discounts":     arr(obj(with(strs("code", "type", "applies", "target", "value", "min_purchase", "starts", "ends", "sheet"), "limit", intg, "row", intg))),
	"return_policy": str,
	"notes":         arr(str),
	"not_imported":  arr(obj(strs("what", "reason"))),
})
