package main

import (
	"log"
	"net/http"
	"os"

	"github.com/gorilla/mux"
	"github.com/usama1031/book-management/pkg/middleware"
	_ "github.com/usama1031/book-management/pkg/models"
	"github.com/usama1031/book-management/pkg/routes"
)

func main() {
	if len(os.Getenv("SECRET_KEY")) < 32 {
		log.Fatal("SECRET_KEY must be set and at least 32 characters long")
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "9011"
	}

	r := mux.NewRouter()

	routes.UserRoutes(r)

	bookStoreRouter := r.PathPrefix("/book").Subrouter()

	bookStoreRouter.Use(middleware.Authentication)

	routes.RegisterBookStoreRoutes(bookStoreRouter)

	log.Println("Server started at http://localhost:" + port)
	log.Fatal(http.ListenAndServe(":"+port, r))

}
