package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func TestSectionWrites(t *testing.T) {
	db := catalogTestDB(t)
	mux := http.NewServeMux()
	registerCatalog(mux, db)
	request := func(method, path, body string, status int) []byte {
		t.Helper()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
		if rec.Code != status {
			t.Fatalf("%s %s: status %d, body %s", method, path, rec.Code, rec.Body.String())
		}
		return rec.Body.Bytes()
	}
	var section catalogSection
	if err := json.Unmarshal(request("POST", "/api/menu-section", `{"name":"Pizza","slug":"pizza","schema":{"options":[{"name":"sauce"}]},"order":12}`, 201), &section); err != nil {
		t.Fatal(err)
	}
	if section.ID == 0 || section.Order != 12 {
		t.Fatalf("unexpected section: %+v", section)
	}
	path := "/api/menu-section/" + strconv.Itoa(section.ID)
	request("POST", "/api/menu-section", `{"name":"Duplicate","slug":"pizza"}`, 409)
	request("POST", "/api/menu-section", `{"name":"Missing"}`, 400)
	request("POST", "/api/menu-section", `{`, 400)
	request("PATCH", path, `{"name":"New pizza"}`, 200)
	var updated catalogSection
	if err := json.Unmarshal(request("GET", path, "", 200), &updated); err != nil {
		t.Fatal(err)
	}
	if updated.Name != "New pizza" || updated.Slug != "pizza" || updated.Order != 12 || string(updated.Schema) != string(section.Schema) {
		t.Fatalf("patch changed other fields: %+v", updated)
	}
	request("PUT", path, `{"name":"Updated","slug":"updated"}`, 200)
	if err := json.Unmarshal(request("GET", path, "", 200), &updated); err != nil {
		t.Fatal(err)
	}
	if updated.Name != "Updated" || updated.Slug != "updated" || updated.Order != 12 || !emptyOptions(updated.Schema) {
		t.Fatalf("unexpected put: %+v", updated)
	}
	var second catalogSection
	if err := json.Unmarshal(request("POST", "/api/menu-section", `{"name":"Second","slug":"second"}`, 201), &second); err != nil {
		t.Fatal(err)
	}
	if second.Order != 999 {
		t.Fatalf("default order = %d", second.Order)
	}
	request("PATCH", path, `{"slug":"second"}`, 409)
	if _, err := db.Exec("INSERT INTO menu_items (\"sectionId\", name, description, \"imageUrl\", data, \"order\", \"updatedAt\") VALUES ($1, 'Item', '', '', '{}', 1, NOW())", section.ID); err != nil {
		t.Fatal(err)
	}
	request("DELETE", path, "", 200)
	request("GET", path, "", 404)
	request("DELETE", path, "", 404)
	request("PUT", path, `{"name":"X","slug":"x"}`, 404)
	request("PATCH", "/api/menu-section/bad", `{"name":"X"}`, 400)
	var count int
	if err := db.QueryRow("SELECT count(*) FROM menu_items WHERE \"sectionId\" = $1", section.ID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("cascade count %d, err %v", count, err)
	}
}

func emptyOptions(raw json.RawMessage) bool {
	var schema struct {
		Options []any `json:"options"`
	}
	return json.Unmarshal(raw, &schema) == nil && schema.Options != nil && len(schema.Options) == 0
}
