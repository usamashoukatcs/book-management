# Book Management API

[![CI](https://github.com/usamashoukatcs/book-management/actions/workflows/ci.yml/badge.svg)](https://github.com/usamashoukatcs/book-management/actions/workflows/ci.yml)

A REST API in Go for managing a personal book list, with user accounts, JWT authentication and per-user access control.

## Features

- Sign up and log in. Passwords are hashed with bcrypt, and a JWT is issued in an HttpOnly cookie.
- Create, list, read, update and delete books. Every book is linked to the user who created it.
- Role-based access: a `USER` sees and changes only their own books, and an `ADMIN` can see and change all books.

## Tech stack

Go · gorilla/mux · GORM + MySQL · golang-jwt v5 · bcrypt · go-playground/validator

## Structure

```
main.go               startup, routes, secret check
pkg/config/           MySQL connection (.env loading)
pkg/routes/           user and book routes
pkg/middleware/       JWT cookie authentication for /book
pkg/controllers/      handlers for users and books
pkg/helpers/          token creation and validation
pkg/models/           GORM models (tables created on start)
pkg/utils/            JSON body parsing
```

## API

| Method | Path | Auth |
|---|---|---|
| POST | `/users/signup/` | – |
| POST | `/users/login/` | – |
| POST | `/book/` | cookie |
| GET | `/book/` | cookie (own books; all books for ADMIN) |
| GET / PUT / DELETE | `/book/{id}` | cookie, owner or ADMIN |

## Setup

1. Create a MySQL database.
2. Run `cp .env.example .env` and fill in the values. `SECRET_KEY` must be at least 32 random characters (`openssl rand -hex 32`).
3. Start the server with `go run .`. It listens on `PORT` (default 9011).

For local development over plain http, set `COOKIE_SECURE=false`. New accounts are always `USER`. To make an admin, change `user_type` in the database.

## Security

- Passwords are hashed with bcrypt (cost 14) and never returned by the API.
- JWTs are signed with HS256, and validation accepts only HS256 and requires an expiry. The server refuses to start unless `SECRET_KEY` is at least 32 characters.
- The session cookie is `HttpOnly`, `SameSite=Strict`, and `Secure` by default.
- Authorisation: a book is only returned, changed or deleted for its owner or an admin (others get 403). The owner is always taken from the token, never from the request body. Signup only copies name, email, phone, password and avatar from the request, so the role and IDs can't be chosen by the client.
- Login returns the same error for an unknown email and a wrong password.
- Input validation: required fields, email format and password length on signup. Book IDs must be positive integers, book name and author are required, and request bodies are limited to 1 MB.
- Error responses don't include internal error details.
- The HTTP server has read, write and idle timeouts.
- CI runs `go vet`, the tests, `govulncheck` and `gosec` on every push and pull request.

## Tests

`go test ./...` runs HTTP tests against the real router with an in-memory SQLite database (no MySQL needed). They check that:

- requests with no token, a forged, unsigned, expired or edited token are rejected with 401
- one user can't read, edit or delete another user's book (403), while an admin can read it
- the book owner always comes from the token, not from the request body
- signup ignores `user_type`, `user_id` and `ID` sent by the client

## Limitations and future work

- There is no refresh endpoint. The refresh token is created but not used, and both tokens are stored in the database in plain text.
- No rate limiting on login.
- No pagination on the book list.

## Credits

The book CRUD layout (`pkg/config`, `pkg/models/book.go`, `utils.ParseBody`, `RegisterBookStoreRoutes`) and the JWT helper structure follow two widely used Go tutorials (a gorilla/mux + GORM bookstore and a JWT-authentication project). This version combines them and adds per-user ownership, roles and the security fixes above.
