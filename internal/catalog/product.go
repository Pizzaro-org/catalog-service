package catalog

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/jackc/pgx/v5/pgconn"
)

type productInput struct {
	SectionID   *int            `json:"sectionId"`
	Name        *string         `json:"name"`
	Description *string         `json:"description"`
	ImageURL    *string         `json:"imageUrl"`
	Data        json.RawMessage `json:"data"`
	Order       *int            `json:"order"`
}

func registerProductWrites(mux *http.ServeMux, db *sql.DB) {
	mux.HandleFunc("POST /api/menu-product", func(w http.ResponseWriter, r *http.Request) {
		input, ok := readProductInput(w, r)
		if !ok {
			return
		}
		if input.SectionID == nil || input.Name == nil || *input.Name == "" || input.ImageURL == nil {
			catalogError(w, 400, "Missing sectionId, name or imageUrl")
			return
		}
		description := ""
		if input.Description != nil {
			description = *input.Description
		}
		order := 999
		if input.Order != nil {
			order = *input.Order
		}
		data := "{}"
		if input.Data != nil && string(input.Data) != "null" {
			data = string(input.Data)
		}
		p, err := scanProduct(db.QueryRowContext(r.Context(),
			"INSERT INTO menu_items (\"sectionId\", name, description, \"imageUrl\", data, \"order\", \"updatedAt\") VALUES ($1, $2, $3, $4, $5::jsonb, $6, NOW()) RETURNING "+productColumns,
			*input.SectionID, *input.Name, description, *input.ImageURL, data, order))
		if productWriteError(w, err, "Failed to create product") {
			return
		}
		catalogJSON(w, 200, p)
	})
	for _, method := range []string{"PUT", "PATCH"} {
		method := method
		mux.HandleFunc(method+" /api/menu-product/{id}", func(w http.ResponseWriter, r *http.Request) {
			id, ok := catalogID(w, r, "/api/menu-product/")
			if !ok {
				return
			}
			input, ok := readProductInput(w, r)
			if !ok {
				return
			}
			if method == "PUT" && (input.Name == nil || *input.Name == "") {
				catalogError(w, 400, "Missing name")
				return
			}
			if input.Name != nil && *input.Name == "" {
				catalogError(w, 400, "Missing name")
				return
			}
			var description any
			var data any
			var sectionID any
			if method == "PUT" {
				description = ""
				data = "{}"
			}
			if input.Description != nil {
				description = *input.Description
			}
			if input.Data != nil {
				data = string(input.Data)
				if string(input.Data) == "null" {
					data = "{}"
				}
			}
			if method == "PATCH" && input.SectionID != nil {
				sectionID = *input.SectionID
			}
			p, err := scanProduct(db.QueryRowContext(r.Context(),
				"UPDATE menu_items SET \"sectionId\" = COALESCE($1, \"sectionId\"), name = COALESCE($2, name), description = COALESCE($3, description), \"imageUrl\" = COALESCE($4, \"imageUrl\"), data = COALESCE($5::jsonb, data), \"order\" = COALESCE($6, \"order\"), \"updatedAt\" = NOW() WHERE id = $7 RETURNING "+productColumns,
				sectionID, input.Name, description, input.ImageURL, data, input.Order, id))
			if productWriteError(w, err, "Failed to update product") {
				return
			}
			catalogJSON(w, 200, p)
		})
	}
	mux.HandleFunc("DELETE /api/menu-product/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := catalogID(w, r, "/api/menu-product/")
		if !ok {
			return
		}
		var deleted int
		err := db.QueryRowContext(r.Context(), "DELETE FROM menu_items WHERE id = $1 RETURNING id", id).Scan(&deleted)
		if productWriteError(w, err, "Failed to delete product") {
			return
		}
		catalogJSON(w, 200, map[string]bool{"success": true})
	})
}

func readProductInput(w http.ResponseWriter, r *http.Request) (productInput, bool) {
	var input productInput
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
	return input, true
}

func productWriteError(w http.ResponseWriter, err error, message string) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, sql.ErrNoRows) {
		catalogError(w, 404, "Not found")
		return true
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		catalogError(w, 400, "Invalid sectionId")
		return true
	}
	catalogError(w, 500, message)
	return true
}
