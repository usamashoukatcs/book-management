package routes_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/golang-jwt/jwt/v5"
	"github.com/gorilla/mux"
	"github.com/usama1031/book-management/pkg/config"
	"github.com/usama1031/book-management/pkg/helpers"
	"github.com/usama1031/book-management/pkg/models"
	"github.com/usama1031/book-management/pkg/routes"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const testSecret = "test-secret-key-that-is-at-least-32-chars"

func setup(t *testing.T) *mux.Router {
	t.Helper()
	t.Setenv("SECRET_KEY", testSecret)

	db, err := gorm.Open(sqlite.Open("file::memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)

	config.SetDB(db)
	if err := models.Init(db); err != nil {
		t.Fatal(err)
	}

	return routes.NewRouter()
}

type user struct {
	email, uid, userType string
}

func tokenFor(t *testing.T, u user) string {
	t.Helper()
	token, _, err := helpers.GenerateAllTokens(u.email, "Test", "User", u.userType, u.uid)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func signToken(t *testing.T, key string, claims jwt.Claims) string {
	t.Helper()
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(key))
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func send(router *mux.Router, method, path, token string, body any) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	if body != nil {
		json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.AddCookie(&http.Cookie{Name: "token", Value: token})
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func createBook(t *testing.T, router *mux.Router, owner user, name string) uint {
	t.Helper()
	rec := send(router, http.MethodPost, "/book/", tokenFor(t, owner), map[string]string{"name": name, "author": "Someone"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("could not create book: %d %s", rec.Code, rec.Body)
	}
	var b models.Book
	json.NewDecoder(rec.Body).Decode(&b)
	return b.ID
}

func TestRequestsWithoutAValidTokenAreRejected(t *testing.T) {
	router := setup(t)
	alice := user{"alice@example.com", "alice-id", "USER"}

	claimsFor := func(expires time.Time) *helpers.SignedDetails {
		return &helpers.SignedDetails{
			Email: alice.email, Uid: alice.uid, User_type: "ADMIN",
			RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(expires)},
		}
	}

	noneToken, _ := jwt.NewWithClaims(jwt.SigningMethodNone, claimsFor(time.Now().Add(time.Hour))).
		SignedString(jwt.UnsafeAllowNoneSignatureType)

	valid := tokenFor(t, alice)
	parts := strings.Split(valid, ".")
	payload, _ := base64.RawURLEncoding.DecodeString(parts[1])
	payload = bytes.Replace(payload, []byte(`"User_type":"USER"`), []byte(`"User_type":"ADMIN"`), 1)
	tampered := parts[0] + "." + base64.RawURLEncoding.EncodeToString(payload) + "." + parts[2]

	cases := map[string]string{
		"no token":                            "",
		"garbage token":                       "not-a-jwt",
		"signed with the wrong key":           signToken(t, "attacker-guessed-key-attacker-guessed", claimsFor(time.Now().Add(time.Hour))),
		"signed with an empty key":            signToken(t, "", claimsFor(time.Now().Add(time.Hour))),
		"alg none (no signature)":             noneToken,
		"expired":                             signToken(t, testSecret, claimsFor(time.Now().Add(-time.Minute))),
		"no expiry claim":                     signToken(t, testSecret, &helpers.SignedDetails{Uid: alice.uid}),
		"role changed to ADMIN after signing": tampered,
	}

	for name, token := range cases {
		t.Run(name, func(t *testing.T) {
			rec := send(router, http.MethodGet, "/book/", token, nil)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("expected 401, got %d: %s", rec.Code, rec.Body)
			}
		})
	}

	t.Run("a correctly signed token is accepted", func(t *testing.T) {
		rec := send(router, http.MethodGet, "/book/", valid, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
		}
	})
}

func TestUserCannotReachAnotherUsersBook(t *testing.T) {
	router := setup(t)
	alice := user{"alice@example.com", "alice-id", "USER"}
	bob := user{"bob@example.com", "bob-id", "USER"}
	admin := user{"admin@example.com", "admin-id", "ADMIN"}

	bookID := createBook(t, router, alice, "Alice's diary")
	path := fmt.Sprintf("/book/%d", bookID)
	bobToken := tokenFor(t, bob)

	t.Run("bob cannot read it", func(t *testing.T) {
		if rec := send(router, http.MethodGet, path, bobToken, nil); rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d", rec.Code)
		}
	})

	t.Run("bob cannot edit it", func(t *testing.T) {
		rec := send(router, http.MethodPut, path, bobToken, map[string]string{"name": "Hacked"})
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d", rec.Code)
		}
	})

	t.Run("bob cannot delete it", func(t *testing.T) {
		if rec := send(router, http.MethodDelete, path, bobToken, nil); rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d", rec.Code)
		}
	})

	t.Run("bob's list does not include it", func(t *testing.T) {
		rec := send(router, http.MethodGet, "/book/", bobToken, nil)
		if strings.Contains(rec.Body.String(), "Alice's diary") {
			t.Fatalf("bob's list leaked alice's book: %s", rec.Body)
		}
	})

	t.Run("the book is unchanged", func(t *testing.T) {
		rec := send(router, http.MethodGet, path, tokenFor(t, alice), nil)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Alice's diary") {
			t.Fatalf("alice's book was changed: %d %s", rec.Code, rec.Body)
		}
	})

	t.Run("an admin can read it", func(t *testing.T) {
		if rec := send(router, http.MethodGet, path, tokenFor(t, admin), nil); rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
	})

	t.Run("a missing book is 404", func(t *testing.T) {
		if rec := send(router, http.MethodGet, "/book/9999", bobToken, nil); rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d", rec.Code)
		}
	})
}

func TestBookOwnerComesFromTheToken(t *testing.T) {
	router := setup(t)
	alice := user{"alice@example.com", "alice-id", "USER"}
	bob := user{"bob@example.com", "bob-id", "USER"}

	aliceBook := createBook(t, router, alice, "Alice's diary")

	rec := send(router, http.MethodPost, "/book/", tokenFor(t, bob), map[string]any{
		"name": "Planted book", "author": "Bob", "uid": alice.uid, "ID": aliceBook,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create failed: %d %s", rec.Code, rec.Body)
	}

	var planted models.Book
	json.NewDecoder(rec.Body).Decode(&planted)
	if planted.UserID != bob.uid {
		t.Errorf("owner = %q, want %q", planted.UserID, bob.uid)
	}
	if planted.ID == aliceBook {
		t.Error("client chose the book id and overwrote alice's book")
	}

	bobBook := fmt.Sprintf("/book/%d", planted.ID)
	send(router, http.MethodPut, bobBook, tokenFor(t, bob), map[string]any{"uid": alice.uid})
	var after models.Book
	config.GetDB().First(&after, planted.ID)
	if after.UserID != bob.uid {
		t.Errorf("update changed the owner to %q", after.UserID)
	}
}

func TestSignupCannotChooseRoleOrIds(t *testing.T) {
	router := setup(t)

	rec := send(router, http.MethodPost, "/users/signup/", "", map[string]any{
		"first_name": "Mallory",
		"last_name":  "Attacker",
		"email":      "mallory@example.com",
		"Password":   "password123",
		"phone":      "555-0100",
		"user_type":  "ADMIN",
		"user_id":    "admin-id",
		"ID":         500,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("signup failed: %d %s", rec.Code, rec.Body)
	}

	var mallory models.User
	config.GetDB().Where("email = ?", "mallory@example.com").First(&mallory)

	if *mallory.User_type != "USER" {
		t.Errorf("user_type = %q, want USER", *mallory.User_type)
	}
	if mallory.User_id == "admin-id" {
		t.Error("client chose its own user_id")
	}
	if mallory.ID == 500 {
		t.Error("client chose its own database ID")
	}
}
