package routes

import (
	"github.com/gorilla/mux"
	"github.com/usama1031/book-management/pkg/middleware"
)

func NewRouter() *mux.Router {
	r := mux.NewRouter()

	UserRoutes(r)

	bookStoreRouter := r.PathPrefix("/book").Subrouter()
	bookStoreRouter.Use(middleware.Authentication)
	RegisterBookStoreRoutes(bookStoreRouter)

	return r
}
