package main

import (
	"database/sql"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/Pizzaro-org/catalog-service/internal/catalog"
	"github.com/Pizzaro-org/catalog-service/internal/server"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func main() {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL is required")
	}
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		log.Fatal("failed to configure database")
	}
	defer db.Close()

	token := os.Getenv("SERVICE_TOKEN")
	if token == "" {
		log.Fatal("SERVICE_TOKEN is required")
	}
	api := http.NewServeMux()
	catalog.Register(api, db)
	srv := &http.Server{
		Addr:              ":8080",
		Handler:           server.New(db, api, token),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Fatal(srv.ListenAndServe())
}
