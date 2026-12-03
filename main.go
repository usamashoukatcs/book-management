package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/usama1031/book-management/pkg/config"
	"github.com/usama1031/book-management/pkg/models"
	"github.com/usama1031/book-management/pkg/routes"
)

func main() {
	if len(os.Getenv("SECRET_KEY")) < 32 {
		log.Fatal("SECRET_KEY must be set and at least 32 characters long")
	}

	port := 9011
	if p := os.Getenv("PORT"); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 65535 {
			log.Fatal("PORT must be a number between 1 and 65535")
		}
		port = n
	}

	config.Connect()
	if err := models.Init(config.GetDB()); err != nil {
		log.Fatal("database migration failed: ", err)
	}

	r := routes.NewRouter()

	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", port),
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	log.Printf("Server started at http://localhost:%d", port)
	log.Fatal(srv.ListenAndServe())

}
