package controllers

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"github.com/usama1031/book-management/pkg/config"
	"github.com/usama1031/book-management/pkg/helpers"
	"github.com/usama1031/book-management/pkg/models"
	"golang.org/x/crypto/bcrypt"
)

var validate = validator.New()

func HashPassword(password string) string {
	hashedBytes, err := bcrypt.GenerateFromPassword([]byte(password), 14)
	if err != nil {
		log.Panic(err)
	}
	return string(hashedBytes)
}

func VerifyPassword(userPassword string, providedPassword string) (bool, string) {
	err := bcrypt.CompareHashAndPassword([]byte(providedPassword), []byte(userPassword))

	check := true
	msg := ""

	if err != nil {
		msg = "Email or password is incorrect!"
		check = false
	}

	return check, msg
}

func SignUp(w http.ResponseWriter, r *http.Request) {
	var input models.User

	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	user := models.User{
		First_name: input.First_name,
		Last_name:  input.Last_name,
		Email:      input.Email,
		Phone:      input.Phone,
		Password:   input.Password,
		Avatar:     input.Avatar,
	}

	userType := "USER"
	user.User_type = &userType

	if err := validate.Struct(user); err != nil {
		http.Error(w, "Validation Error:"+err.Error(), http.StatusBadRequest)
		return
	}

	var existingUser models.User

	result := config.GetDB().Where("email = ? OR phone = ?", user.Email, user.Phone).First(&existingUser)

	if result.RowsAffected > 0 {
		http.Error(w, "Email or phone already exists", http.StatusConflict)
		return
	}

	hashedPassword := HashPassword(*user.Password)
	user.Password = &hashedPassword

	now := time.Now()

	user.Created_at = now
	user.Updated_at = now

	user.User_id = uuid.New().String()

	token, refreshToken, err := helpers.GenerateAllTokens(*user.Email, *user.First_name, *user.Last_name, *user.User_type, user.User_id)
	if err != nil {
		http.Error(w, "Failed to create user", http.StatusInternalServerError)
		return
	}

	user.Token = &token

	user.Refresh_Token = &refreshToken

	if err := config.GetDB().Create(&user).Error; err != nil {
		log.Println("create user:", err)
		http.Error(w, "Failed to create user", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusCreated, map[string]string{
		"message": "User created successfully",
	})
}

func Login(w http.ResponseWriter, r *http.Request) {
	var user models.User
	var foundUser models.User

	if err := json.NewDecoder(r.Body).Decode(&user); err != nil || user.Email == nil || user.Password == nil {
		http.Error(w, "Email and password are required", http.StatusBadRequest)
		return
	}

	result := config.GetDB().Where("email = ?", user.Email).First(&foundUser)

	if result.RowsAffected == 0 || foundUser.Password == nil || foundUser.User_type == nil {
		http.Error(w, "Email or password is incorrect!", http.StatusUnauthorized)
		return
	}

	isValid, msg := VerifyPassword(*user.Password, *foundUser.Password)

	if !isValid {
		http.Error(w, msg, http.StatusUnauthorized)
		return
	}

	token, refreshToken, err := helpers.GenerateAllTokens(*foundUser.Email, *foundUser.First_name, *foundUser.Last_name, *foundUser.User_type, foundUser.User_id)
	if err != nil {
		http.Error(w, "Login failed", http.StatusInternalServerError)
		return
	}

	foundUser.Token = &token
	foundUser.Refresh_Token = &refreshToken

	foundUser.Updated_at = time.Now()

	config.GetDB().Save(&foundUser)

	http.SetCookie(w, &http.Cookie{ // #nosec G124 -- Secure is on unless COOKIE_SECURE=false is set for local http development
		Name:     "token",
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   os.Getenv("COOKIE_SECURE") != "false",
		SameSite: http.SameSiteStrictMode,
		MaxAge:   3600,
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"user_id":    foundUser.User_id,
		"email":      foundUser.Email,
		"first_name": foundUser.First_name,
		"last_name":  foundUser.Last_name,
		"user_type":  foundUser.User_type,
	})

}
