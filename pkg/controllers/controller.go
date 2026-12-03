package controllers

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/gorilla/mux"
	"github.com/usama1031/book-management/pkg/config"
	"github.com/usama1031/book-management/pkg/models"
	"github.com/usama1031/book-management/pkg/utils"
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Println("write response:", err)
	}
}

func bookIDFromPath(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(mux.Vars(r)["bookId"], 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, "Invalid book ID", http.StatusBadRequest)
		return 0, false
	}
	return id, true
}

func canAccess(r *http.Request, book *models.Book) bool {
	userType, _ := r.Context().Value("user_type").(string)
	userID, _ := r.Context().Value("uid").(string)
	return userType == "ADMIN" || (userID != "" && book.UserID == userID)
}

func GetBook(w http.ResponseWriter, r *http.Request) {
	userType, _ := r.Context().Value("user_type").(string)
	userID, _ := r.Context().Value("uid").(string)

	var books []models.Book

	if userType == "ADMIN" {
		books = models.GetAllBooks()
	} else {
		res, result := models.GetAllBooksByUserID(userID)
		if result.Error != nil {
			http.Error(w, "Could not retrieve books", http.StatusInternalServerError)
			return
		}
		books = res
	}

	writeJSON(w, http.StatusOK, books)
}

func GetBookByID(w http.ResponseWriter, r *http.Request) {
	id, ok := bookIDFromPath(w, r)
	if !ok {
		return
	}

	bookDetails, res := models.GetBookByID(id)
	if res.Error != nil {
		http.Error(w, "Book not found", http.StatusNotFound)
		return
	}

	if !canAccess(r, bookDetails) {
		http.Error(w, "You do not have permission to access this book", http.StatusForbidden)
		return
	}

	writeJSON(w, http.StatusOK, bookDetails)
}

func CreateBook(w http.ResponseWriter, r *http.Request) {
	userID, _ := r.Context().Value("uid").(string)

	newBook := &models.Book{}
	if err := utils.ParseBody(r, newBook); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	if strings.TrimSpace(newBook.Name) == "" || strings.TrimSpace(newBook.Author) == "" {
		http.Error(w, "name and author are required", http.StatusBadRequest)
		return
	}

	newBook.ID = 0
	newBook.UserID = userID

	writeJSON(w, http.StatusCreated, newBook.CreateBook())
}

func DeleteBook(w http.ResponseWriter, r *http.Request) {
	id, ok := bookIDFromPath(w, r)
	if !ok {
		return
	}

	bookDetails, result := models.GetBookByID(id)
	if result.Error != nil {
		http.Error(w, "Book not found", http.StatusNotFound)
		return
	}

	if !canAccess(r, bookDetails) {
		http.Error(w, "You do not have permission to perform this action", http.StatusForbidden)
		return
	}

	models.DeleteBook(id)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Book deleted"})
}

func UpdateBook(w http.ResponseWriter, r *http.Request) {
	id, ok := bookIDFromPath(w, r)
	if !ok {
		return
	}

	updateBook := &models.Book{}
	if err := utils.ParseBody(r, updateBook); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	bookDetails, res := models.GetBookByID(id)
	if res.Error != nil {
		http.Error(w, "Book not found", http.StatusNotFound)
		return
	}

	if !canAccess(r, bookDetails) {
		http.Error(w, "You do not have permission to perform this action", http.StatusForbidden)
		return
	}

	if updateBook.Name != "" {
		bookDetails.Name = updateBook.Name
	}

	if updateBook.Author != "" {
		bookDetails.Author = updateBook.Author
	}

	if updateBook.Publication != "" {
		bookDetails.Publication = updateBook.Publication
	}

	if err := config.GetDB().Save(bookDetails).Error; err != nil {
		log.Println("update book:", err)
		http.Error(w, "Failed to update book", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, bookDetails)
}
