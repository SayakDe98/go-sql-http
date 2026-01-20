package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"

	_ "github.com/go-sql-driver/mysql"
)

var db *sql.DB

type User struct {
	Id   int    `json:"id"`
	Name string `json:"name"`
	Age  int    `json:"age"`
}

type APIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Error   error  `json:"error"`
}
type APIResponse struct {
	Data  any       `json:"data,omitempty"`
	Error *APIError `json:"error,omitempty"`
}

// func WriteSuccess (w http.ResponseWriter, data interface{}, status int) {
func WriteSuccess(w http.ResponseWriter, data any, status int) { // both are same
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(APIResponse{
		Data:  data,
		Error: nil,
	})
}
func WriteError(w http.ResponseWriter, err error, status int, code string, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(APIResponse{
		Data:  nil,
		Error: &APIError{Code: code, Message: message, Error: err},
	})
}
func ConnectDB() (*sql.DB, error) {
	// user:password@tcp(host:port)/dbname
	uri := "root:@tcp(localhost:3306)/users"
	db, err := sql.Open("mysql", uri)
	if err != nil {
		return nil, err
	}
	err = db.Ping()
	if err != nil {
		return nil, err
	}
	fmt.Println("Connected to MySQL Successfully")
	return db, nil
}
func GetUser(w http.ResponseWriter, r *http.Request) {
	id, ok := r.Context().Value("userID").(int)
	if !ok {
		WriteError(w, nil, http.StatusBadRequest, "BAD_REQUEST", "Invalid user id")
		return
	}

	row := db.QueryRow(
		`SELECT id, name, age FROM users WHERE id = ?`,
		id,
	)

	var user User
	if err := row.Scan(&user.Id, &user.Name, &user.Age); err != nil {
		if err == sql.ErrNoRows {
			WriteError(w, err, http.StatusNotFound, "NOT_FOUND", "User not found")
			return
		}
		WriteError(w, err, http.StatusInternalServerError, "DB_ERROR", "Unable to fetch user")
		return
	}

	WriteSuccess(w, user, http.StatusOK)
}

func GetUsers(w http.ResponseWriter, r *http.Request) {
	rows, err := db.Query(`SELECT id, name, age FROM users`)
	if err != nil {
		WriteError(w, err, http.StatusInternalServerError, "DB_ERROR", "Unable to fetch users")
		return
	}
	defer rows.Close()

	var users []User
	for rows.Next() {
		var user User
		if err := rows.Scan(&user.Id, &user.Name, &user.Age); err != nil {
			WriteError(w, err, http.StatusInternalServerError, "ROW_ERROR", "Unable to scan user")
			return
		}
		users = append(users, user)
	}

	if err := rows.Err(); err != nil {
		WriteError(w, err, http.StatusInternalServerError, "DB_ERROR", "Row iteration failed")
		return
	}

	WriteSuccess(w, users, http.StatusOK)
}

func CreateUser(w http.ResponseWriter, r *http.Request) {
	var user User

	if err := json.NewDecoder(r.Body).Decode(&user); err != nil {
		WriteError(w, err, http.StatusBadRequest, "BAD_REQUEST", "Invalid JSON")
		return
	}

	result, err := db.Exec(
		`INSERT INTO users (name, age) VALUES (?, ?)`,
		user.Name, user.Age,
	)
	if err != nil {
		WriteError(w, err, http.StatusInternalServerError, "DB_ERROR", "Failed to create user")
		return
	}

	id, err := result.LastInsertId()
	if err != nil {
		WriteError(w, err, http.StatusInternalServerError, "DB_ERROR", "Failed to get inserted id")
		return
	}

	user.Id = int(id)
	WriteSuccess(w, user, http.StatusCreated)
}

func UpdateUser(w http.ResponseWriter, r *http.Request) {
	id, ok := r.Context().Value("userID").(int)
	if !ok {
		WriteError(w, nil, http.StatusBadRequest, "BAD_REQUEST", "Invalid user id")
		return
	}
	var user User
	err := json.NewDecoder(r.Body).Decode(&user)
	if err != nil {
		WriteError(w, err, http.StatusBadRequest, "BAD_REQUEST", "Bad Request")
		return
	}
	row, err := db.Exec(`UPDATE users SET name = ?, age = ? WHERE id = ?`, user.Name, user.Age, id)
	var rowsAffected int64
	rowsAffected, err = row.RowsAffected()
	if err != nil {
		WriteError(w, err, http.StatusBadRequest, "USER_DOES_NOT_EXIST", "User Does Not Exist")
		return
	}
	if rowsAffected == 0 {
		WriteError(w, nil, http.StatusBadRequest, "NO_ROWS_AFFECTED", "No Rows Affected")
		return
	}
	user.Id = id
	WriteSuccess(w, user, http.StatusAccepted)
	return
}
func DeleteUser(w http.ResponseWriter, r *http.Request) {
	id, ok := r.Context().Value("userID").(int)
	if !ok {
		WriteError(w, nil, http.StatusBadRequest, "BAD_REQUEST", "Invalid user id")
		return
	}
	res, _ := db.Exec(`DELETE FROM users WHERE id = ?`, id)
	rowsAffected, _ := res.RowsAffected()
	if rowsAffected == 0 {
		WriteError(w, nil, http.StatusBadRequest, "USER_DOES_NOT_EXIST", "User Does Not Exist")
		return
	}
	WriteSuccess(w, nil, http.StatusNoContent)
	return
}
func userHandler(w http.ResponseWriter, r *http.Request) {
	idStr := strings.TrimPrefix(r.URL.Path, "/api/v1/users/")
	if idStr == "" {
		http.NotFound(w, r)
		return
	}

	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "Invalid user id", http.StatusBadRequest)
		return
	}

	// attach id to request context
	ctx := context.WithValue(r.Context(), "userID", id)
	r = r.WithContext(ctx)

	switch r.Method {
	case http.MethodGet:
		GetUser(w, r)
	case http.MethodPut:
		UpdateUser(w, r)
	case http.MethodDelete:
		DeleteUser(w, r)
	default:
		w.Header().Set("Allow", "GET, PUT, DELETE")
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
	}
}

func usersHandler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		GetUsers(w, r)
	case http.MethodPost:
		CreateUser(w, r)
	default:
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
	}
}

func main() {
	var err error
	db, err = ConnectDB()
	if err != nil {
		panic(err)
	}
	http.HandleFunc("/api/v1/users", usersHandler) // collection
	http.HandleFunc("/api/v1/users/", userHandler) // resource

	log.Println("Server running successfully on port 8080")

	if err := http.ListenAndServe(":8080", nil); err != nil {
		log.Fatal(err)
	}
}
