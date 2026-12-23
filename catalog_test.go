package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

func catalogTestDB(t *testing.T) *sql.DB {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	admin := stdlib.OpenDB(*cfg)
	t.Cleanup(func() { admin.Close() })
	var random [12]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	schema := "catalog_test_" + hex.EncodeToString(random[:])
	if _, err := admin.ExecContext(context.Background(), "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.ExecContext(context.Background(), "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	cfg.RuntimeParams["search_path"] = schema
	db := stdlib.OpenDB(*cfg)
	t.Cleanup(func() { db.Close() })
	ddl, err := os.ReadFile("schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(ddl)); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestCatalogRead(t *testing.T) {
	db := catalogTestDB(t)
	_, err := db.Exec(`
        INSERT INTO menu_sections (name, slug, schema, "order", "updatedAt")
        VALUES ('Second', 'second', '{"options":[]}', 20, NOW()),
               ('First', 'first', '{"options":[{"name":"sauce"}]}', 10, NOW());
        INSERT INTO menu_items ("sectionId", name, description, "imageUrl", data, "order", "updatedAt")
        VALUES (2, 'Later', '', '/later.png', '[]', 20, NOW()),
               (2, 'Earlier', 'desc', '/early.png', '[{"name":"small"}]', 10, NOW());
    `)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	registerCatalog(mux, db)
	get := func(path string, status int) []byte {
		t.Helper()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != status {
			t.Fatalf("%s: status %d, body %s", path, rec.Code, rec.Body.String())
		}
		return rec.Body.Bytes()
	}
	var sections []catalogSection
	if err := json.Unmarshal(get("/api/menu-section", 200), &sections); err != nil {
		t.Fatal(err)
	}
	if len(sections) != 2 || sections[0].Name != "First" || len(sections[0].Items) != 2 ||
		sections[0].Items[0].Name != "Earlier" || sections[1].Items == nil || len(sections[1].Items) != 0 {
		t.Fatalf("unexpected sections: %+v", sections)
	}
	var section catalogSection
	if err := json.Unmarshal(get("/api/menu-section/2", 200), &section); err != nil {
		t.Fatal(err)
	}
	if section.ID != 2 || len(section.Items) != 2 || !json.Valid(section.Schema) {
		t.Fatalf("unexpected section: %+v", section)
	}
	var products []catalogProduct
	if err := json.Unmarshal(get("/api/menu-product", 200), &products); err != nil {
		t.Fatal(err)
	}
	if len(products) != 2 || products[0].Name != "Earlier" {
		t.Fatalf("unexpected products: %+v", products)
	}
	var product catalogProduct
	if err := json.Unmarshal(get("/api/menu-product/2", 200), &product); err != nil {
		t.Fatal(err)
	}
	if product.Name != "Earlier" || !json.Valid(product.Data) {
		t.Fatalf("unexpected product: %+v", product)
	}
	get("/api/menu-section/9999", 404)
	get("/api/menu-product/9999", 404)
	get("/api/menu-section/invalid", 400)
	get("/api/menu-product/invalid", 400)
	get("/api/menu-section/1/extra", 404)
}

func TestCatalogReadMethods(t *testing.T) {
	mux := http.NewServeMux()
	registerCatalog(mux, nil)
	for _, path := range []string{"/api/menu-section", "/api/menu-section/1", "/api/menu-product", "/api/menu-product/1"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, nil))
		if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != http.MethodGet {
			t.Fatalf("%s: status %d, allow %q", path, rec.Code, rec.Header().Get("Allow"))
		}
	}
}
