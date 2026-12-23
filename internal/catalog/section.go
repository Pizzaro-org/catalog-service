package catalog

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/jackc/pgx/v5/pgconn"
)

type sectionInput struct {
	Name   *string         `json:"name"`
	Slug   *string         `json:"slug"`
	Schema json.RawMessage `json:"schema"`
	Order  *int            `json:"order"`
}

func registerSectionWrites(mux *http.ServeMux, db *sql.DB) {
	mux.HandleFunc("POST /api/menu-section", func(w http.ResponseWriter, r *http.Request) {
		input, ok := readSectionInput(w, r, true)
		if !ok {
			return
		}
		if input.Order == nil {
			order := 999
			input.Order = &order
		}
		schema := sectionSchemaOrDefault(input.Schema)
		s, err := scanSection(db.QueryRowContext(r.Context(),
			"INSERT INTO menu_sections (name, slug, schema, \"order\", \"updatedAt\") VALUES ($1, $2, $3::jsonb, $4, NOW()) RETURNING "+sectionColumns,
			*input.Name, *input.Slug, string(schema), *input.Order))
		if sectionWriteError(w, err, "Failed to create section") {
			return
		}
		catalogJSON(w, http.StatusCreated, sectionWriteResponse(s))
	})
	for _, method := range []string{"PUT", "PATCH"} {
		method := method
		mux.HandleFunc(method+" /api/menu-section/{id}", func(w http.ResponseWriter, r *http.Request) {
			id, ok := catalogID(w, r, "/api/menu-section/")
			if !ok {
				return
			}
			input, ok := readSectionInput(w, r, method == "PUT")
			if !ok {
				return
			}
			var schema any
			if method == "PUT" || input.Schema != nil {
				schema = string(sectionSchemaOrDefault(input.Schema))
			}
			s, err := scanSection(db.QueryRowContext(r.Context(),
				"UPDATE menu_sections SET name = COALESCE($1, name), slug = COALESCE($2, slug), schema = COALESCE($3::jsonb, schema), \"order\" = COALESCE($4, \"order\"), \"updatedAt\" = NOW() WHERE id = $5 RETURNING "+sectionColumns,
				input.Name, input.Slug, schema, input.Order, id))
			if sectionWriteError(w, err, "Failed to update section") {
				return
			}
			catalogJSON(w, http.StatusOK, sectionWriteResponse(s))
		})
	}
	mux.HandleFunc("DELETE /api/menu-section/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := catalogID(w, r, "/api/menu-section/")
		if !ok {
			return
		}
		var deleted int
		err := db.QueryRowContext(r.Context(), "DELETE FROM menu_sections WHERE id = $1 RETURNING id", id).Scan(&deleted)
		if sectionWriteError(w, err, "Failed to delete section") {
			return
		}
		catalogJSON(w, http.StatusOK, map[string]bool{"success": true})
	})
}

func readSectionInput(w http.ResponseWriter, r *http.Request, required bool) (sectionInput, bool) {
	var input sectionInput
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := decoder.Decode(&input); err != nil {
		catalogError(w, 400, "Invalid JSON")
		return input, false
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		catalogError(w, 400, "Invalid JSON")
		return input, false
	}
	if (required && (input.Name == nil || input.Slug == nil)) ||
		(input.Name != nil && *input.Name == "") || (input.Slug != nil && *input.Slug == "") {
		catalogError(w, 400, "Missing name or slug")
		return input, false
	}
	return input, true
}

func sectionSchemaOrDefault(schema json.RawMessage) json.RawMessage {
	if len(schema) == 0 || string(schema) == "null" {
		return json.RawMessage(`{"options":[]}`)
	}
	return schema
}

func sectionWriteError(w http.ResponseWriter, err error, message string) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, sql.ErrNoRows) {
		catalogError(w, 404, "Not found")
		return true
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		catalogError(w, 409, "Slug already exists")
		return true
	}
	catalogError(w, 500, message)
	return true
}

func sectionWriteResponse(s catalogSection) map[string]any {
	return map[string]any{"id": s.ID, "name": s.Name, "slug": s.Slug, "schema": s.Schema,
		"order": s.Order, "createdAt": s.CreatedAt, "updatedAt": s.UpdatedAt}
}
