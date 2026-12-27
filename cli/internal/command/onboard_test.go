package command

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"
)

const example = "../../../apps/admin/public/templates/assisted-onboarding/mark8ly-onboarding-example.xlsx"

type fakeStore struct {
	mu    sync.Mutex
	calls []string
	have  map[string]string
}

func (f *fakeStore) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	body, _ := io.ReadAll(r.Body)
	key := r.Method + " " + strings.TrimPrefix(r.URL.Path, "/api/cli/stores/S/")
	f.calls = append(f.calls, key)
	w.Header().Set("Content-Type", "application/json")
	switch key {
	case "GET warehouses", "GET categories", "GET coupons", "GET products":
		if v, ok := f.have[key]; ok {
			_, _ = io.WriteString(w, v)
			return
		}
		_, _ = io.WriteString(w, `{"data":[]}`)
	case "POST warehouses":
		w.WriteHeader(201)
		_, _ = io.WriteString(w, `{"data":{"id":"wh-`+strings.ToLower(jsonField(body, "name"))[:4]+`"}}`)
	case "POST categories":
		w.WriteHeader(201)
		_, _ = io.WriteString(w, `{"data":{"id":"cat-`+jsonField(body, "slug")+`"}}`)
	case "POST products":
		w.WriteHeader(201)
		var req struct {
			Variants []struct {
				SKU string `json:"sku"`
			} `json:"variants"`
		}
		_ = json.Unmarshal(body, &req)
		out := `{"id":"p-` + jsonField(body, "handle") + `","variants":[`
		for i, v := range req.Variants {
			if i > 0 {
				out += ","
			}
			out += `{"id":"v-` + v.SKU + `","sku":"` + v.SKU + `"}`
		}
		_, _ = io.WriteString(w, out+`]}`)
	case "POST coupons":
		w.WriteHeader(201)
		_, _ = io.WriteString(w, `{"data":{"id":"c1"}}`)
	case "GET branding":
		_, _ = io.WriteString(w, `{"data":{"homepage_content":{"sections":[{"type":"text"}],"hero":{"heading":"old","enabled":false}}}}`)
	default:
		_, _ = io.WriteString(w, `{"data":{}}`)
	}
}

func jsonField(body []byte, name string) string {
	var m map[string]any
	_ = json.Unmarshal(body, &m)
	s, _ := m[name].(string)
	return s
}

func TestApplyReportShapeUnchanged(t *testing.T) {
	if _, err := os.Stat(example); err != nil {
		t.Skip("template not present")
	}
	srv := httptest.NewServer(&fakeStore{})
	defer srv.Close()
	s := session{Store: store{ID: "S"}}
	got, err := onboardApply(context.Background(), newClient(srv.URL, "t"), s, example, "", false, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(got)
	var report map[string]json.RawMessage
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatal(err)
	}
	var keys []string
	for k := range report {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if strings.Join(keys, ",") != "dry_run,failed,steps,store_id,warnings" {
		t.Errorf("report keys = %v", keys)
	}
	var steps []struct {
		Step string `json:"step"`
	}
	_ = json.Unmarshal(report["steps"], &steps)
	var names []string
	for _, st := range steps {
		names = append(names, st.Step)
	}
	if strings.Join(names, ",") != "warehouses,categories,products,stock,discounts,storefront" {
		t.Errorf("steps = %v", names)
	}
	var store string
	_ = json.Unmarshal(report["store_id"], &store)
	if store != "S" {
		t.Errorf("store_id = %q", store)
	}
}
