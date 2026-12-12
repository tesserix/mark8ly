//go:build integration

package product_test

import (
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/mark8ly/marketplace-api/internal/product"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
	"reflect"
	"testing"
)

func TestUpdateBasicsPersistsPostgresTagsAndPreservesTenantScope(t *testing.T) {
	for i, tags := range [][]string{{"cli-demo", "development", "multi-image-verified"}, {}, {"unicode-雪", `quote"tag`, `back\slash`}} {
		t.Run([]string{"multiple tags", "empty tags", "unicode and escaped tags"}[i], func(t *testing.T) {
			db := testdb.NewTx(t)
			if err := db.Exec(`CREATE TEMP TABLE products (id uuid PRIMARY KEY, store_id uuid NOT NULL, tenant_id uuid NOT NULL, title text, tags text[] NOT NULL DEFAULT '{}', deleted_at timestamptz, updated_at timestamptz) ON COMMIT DROP`).Error; err != nil {
				t.Fatal(err)
			}
			id, store, tenant := uuid.NewString(), uuid.NewString(), uuid.NewString()
			if err := db.Exec(`INSERT INTO products(id,store_id,tenant_id,title,tags) VALUES (?,?,?,'Demo',ARRAY['old'])`, id, store, tenant).Error; err != nil {
				t.Fatal(err)
			}
			repo := product.NewRepository(db)
			fields := map[string]any{"tags": tags, "title": "Updated demo"}
			if err := repo.UpdateBasicsInTx(t.Context(), db, id, store, tenant, fields); err != nil {
				t.Fatalf("update tags: %v", err)
			}
			var got struct {
				Tags  pq.StringArray
				Title string
			}
			if err := db.Raw(`SELECT tags,title FROM products WHERE id=?`, id).Row().Scan(&got.Tags, &got.Title); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual([]string(got.Tags), tags) || got.Title != "Updated demo" {
				t.Fatalf("stored tags=%v title=%q", got.Tags, got.Title)
			}
			if _, ok := fields["tags"].([]string); !ok {
				t.Fatal("repository changed caller input")
			}
			if err := repo.UpdateBasicsInTx(t.Context(), db, id, store, uuid.NewString(), map[string]any{"tags": []string{"foreign"}}); err == nil {
				t.Fatal("foreign tenant changed product")
			}
		})
	}
}
