package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type catalogProduct struct {
	ID          int             `json:"id"`
	SectionID   int             `json:"sectionId"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	ImageURL    string          `json:"imageUrl"`
	Data        json.RawMessage `json:"data"`
	CreatedAt   time.Time       `json:"createdAt"`
	UpdatedAt   time.Time       `json:"updatedAt"`
	Order       int             `json:"order"`
}

type catalogSection struct {
	ID        int              `json:"id"`
	Name      string           `json:"name"`
	Slug      string           `json:"slug"`
	Schema    json.RawMessage  `json:"schema"`
	Order     int              `json:"order"`
	CreatedAt time.Time        `json:"createdAt"`
	UpdatedAt time.Time        `json:"updatedAt"`
	Items     []catalogProduct `json:"items"`
}

type catalogScanner interface {
	Scan(...any) error
}

const productColumns = `id, "sectionId", name, description, "imageUrl", data, "createdAt", "updatedAt", "order"`
const sectionColumns = `id, name, slug, schema, "order", "createdAt", "updatedAt"`

func scanProduct(row catalogScanner) (catalogProduct, error) {
	var p catalogProduct
	err := row.Scan(&p.ID, &p.SectionID, &p.Name, &p.Description, &p.ImageURL, &p.Data, &p.CreatedAt, &p.UpdatedAt, &p.Order)
	return p, err
}

func scanSection(row catalogScanner) (catalogSection, error) {
	var s catalogSection
	err := row.Scan(&s.ID, &s.Name, &s.Slug, &s.Schema, &s.Order, &s.CreatedAt, &s.UpdatedAt)
	s.Items = []catalogProduct{}
	return s, err
}

func catalogJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func catalogError(w http.ResponseWriter, status int, message string) {
	catalogJSON(w, status, map[string]string{"error": message})
}

func catalogID(w http.ResponseWriter, r *http.Request, prefix string) (int, bool) {
	raw := strings.TrimPrefix(r.URL.Path, prefix)
	if raw == "" || strings.Contains(raw, "/") {
		http.NotFound(w, r)
		return 0, false
	}
	id, err := strconv.Atoi(raw)
	if err != nil {
		catalogError(w, http.StatusBadRequest, "Invalid id")
		return 0, false
	}
	return id, true
}

func registerCatalog(mux *http.ServeMux, db *sql.DB) {
	mux.HandleFunc("/api/menu-section", func(w http.ResponseWriter, r *http.Request) {
		if !catalogGet(w, r) {
			return
		}
		sections := []catalogSection{}
		rows, err := db.QueryContext(r.Context(), "SELECT "+sectionColumns+` FROM menu_sections ORDER BY "order" ASC, id ASC`)
		if err != nil {
			catalogError(w, 500, "Failed to fetch sections")
			return
		}
		for rows.Next() {
			s, err := scanSection(rows)
			if err != nil {
				rows.Close()
				catalogError(w, 500, "Failed to fetch sections")
				return
			}
			sections = append(sections, s)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			catalogError(w, 500, "Failed to fetch sections")
			return
		}
		products, err := listCatalogProducts(r, db, nil)
		if err != nil {
			catalogError(w, 500, "Failed to fetch sections")
			return
		}
		indexes := make(map[int]int, len(sections))
		for i := range sections {
			indexes[sections[i].ID] = i
		}
		for _, p := range products {
			if i, ok := indexes[p.SectionID]; ok {
				sections[i].Items = append(sections[i].Items, p)
			}
		}
		catalogJSON(w, 200, sections)
	})
	mux.HandleFunc("/api/menu-section/", func(w http.ResponseWriter, r *http.Request) {
		if !catalogGet(w, r) {
			return
		}
		id, ok := catalogID(w, r, "/api/menu-section/")
		if !ok {
			return
		}
		s, err := scanSection(db.QueryRowContext(r.Context(), "SELECT "+sectionColumns+" FROM menu_sections WHERE id = $1", id))
		if errors.Is(err, sql.ErrNoRows) {
			catalogError(w, 404, "Not found")
			return
		}
		if err != nil {
			catalogError(w, 500, "Failed to fetch section")
			return
		}
		s.Items, err = listCatalogProducts(r, db, &id)
		if err != nil {
			catalogError(w, 500, "Failed to fetch section")
			return
		}
		catalogJSON(w, 200, s)
	})
	mux.HandleFunc("/api/menu-product", func(w http.ResponseWriter, r *http.Request) {
		if !catalogGet(w, r) {
			return
		}
		products, err := listCatalogProducts(r, db, nil)
		if err != nil {
			catalogError(w, 500, "Failed to fetch products")
			return
		}
		catalogJSON(w, 200, products)
	})
	mux.HandleFunc("/api/menu-product/", func(w http.ResponseWriter, r *http.Request) {
		if !catalogGet(w, r) {
			return
		}
		id, ok := catalogID(w, r, "/api/menu-product/")
		if !ok {
			return
		}
		p, err := scanProduct(db.QueryRowContext(r.Context(), "SELECT "+productColumns+" FROM menu_items WHERE id = $1", id))
		if errors.Is(err, sql.ErrNoRows) {
			catalogError(w, 404, "Not found")
			return
		}
		if err != nil {
			catalogError(w, 500, "Failed to fetch product")
			return
		}
		catalogJSON(w, 200, p)
	})
}

func catalogGet(w http.ResponseWriter, r *http.Request) bool {
	if r.Method == http.MethodGet {
		return true
	}
	w.Header().Set("Allow", http.MethodGet)
	http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	return false
}

func listCatalogProducts(r *http.Request, db *sql.DB, sectionID *int) ([]catalogProduct, error) {
	query := "SELECT " + productColumns + " FROM menu_items"
	var args []any
	if sectionID != nil {
		query += ` WHERE "sectionId" = $1`
		args = append(args, *sectionID)
	}
	query += ` ORDER BY "order" ASC, id ASC`
	rows, err := db.QueryContext(r.Context(), query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	products := []catalogProduct{}
	for rows.Next() {
		p, err := scanProduct(rows)
		if err != nil {
			return nil, err
		}
		products = append(products, p)
	}
	return products, rows.Err()
}
