package main

import (
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"strconv"
	"unicode/utf8"

	_ "github.com/go-sql-driver/mysql"
	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/mysql"
	"github.com/golang-migrate/migrate/v4/source/iofs"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

type Post struct {
	ID       int    `json:"id,omitempty"`
	Title    string `json:"title"`
	Content  string `json:"content"`
	Category string `json:"category"`
	Status   string `json:"status"`
}

var db *sql.DB

func validate(p Post) map[string]string {
	errs := map[string]string{}
	if utf8.RuneCountInString(p.Title) < 20 {
		errs["title"] = "required, minimal 20 karakter"
	}
	if utf8.RuneCountInString(p.Content) < 200 {
		errs["content"] = "required, minimal 200 karakter"
	}
	if utf8.RuneCountInString(p.Category) < 3 {
		errs["category"] = "required, minimal 3 karakter"
	}
	if p.Status != "publish" && p.Status != "draft" && p.Status != "thrash" {
		errs["status"] = "required, harus salah satu dari: publish, draft, thrash"
	}
	return errs
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

// decode + validasi; return false kalau request invalid (response sudah ditulis)
func readPost(w http.ResponseWriter, r *http.Request) (Post, bool) {
	var p Post
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
		return p, false
	}
	if errs := validate(p); len(errs) > 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"errors": errs})
		return p, false
	}
	return p, true
}

func createArticle(w http.ResponseWriter, r *http.Request) {
	p, ok := readPost(w, r)
	if !ok {
		return
	}
	_, err := db.Exec(`INSERT INTO posts (title, content, category, status) VALUES (?, ?, ?, ?)`,
		p.Title, p.Content, p.Category, p.Status)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{})
}

func listArticles(w http.ResponseWriter, r *http.Request) {
	limit, err1 := strconv.Atoi(r.PathValue("limit"))
	offset, err2 := strconv.Atoi(r.PathValue("offset"))
	if err1 != nil || err2 != nil || limit < 0 || offset < 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "limit/offset harus angka"})
		return
	}
	rows, err := db.Query(`SELECT id, title, content, category, status FROM posts ORDER BY id LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	defer rows.Close()
	posts := []Post{}
	for rows.Next() {
		var p Post
		rows.Scan(&p.ID, &p.Title, &p.Content, &p.Category, &p.Status)
		posts = append(posts, p)
	}
	writeJSON(w, http.StatusOK, posts)
}

func getArticle(w http.ResponseWriter, r *http.Request) {
	var p Post
	err := db.QueryRow(`SELECT id, title, content, category, status FROM posts WHERE id = ?`, r.PathValue("id")).
		Scan(&p.ID, &p.Title, &p.Content, &p.Category, &p.Status)
	if errors.Is(err, sql.ErrNoRows) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "article tidak ditemukan"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func updateArticle(w http.ResponseWriter, r *http.Request) {
	p, ok := readPost(w, r)
	if !ok {
		return
	}
	res, err := db.Exec(`UPDATE posts SET title = ?, content = ?, category = ?, status = ? WHERE id = ?`,
		p.Title, p.Content, p.Category, p.Status, r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		// Catatan: RowsAffected juga 0 kalau data yang dikirim sama persis dengan yang tersimpan.
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "article tidak ditemukan"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{})
}

func deleteArticle(w http.ResponseWriter, r *http.Request) {
	res, err := db.Exec(`DELETE FROM posts WHERE id = ?`, r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "article tidak ditemukan"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{})
}

// Allow-all cukup untuk API publik tanpa auth/cookie; persempit origin kalau nanti ada auth.
func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func main() {
	dsn := os.Getenv("DB_DSN")
	if dsn == "" {
		dsn = "root:@tcp(127.0.0.1:3306)/article?multiStatements=true"
	}

	src, err := iofs.New(migrationsFS, "migrations")
	if err != nil {
		log.Fatal("migrate source: ", err)
	}
	m, err := migrate.NewWithSourceInstance("iofs", src, "mysql://"+dsn)
	if err != nil {
		log.Fatal("migrate init (MySQL nyala & DSN bener?): ", err)
	}
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		log.Fatal("migrate up: ", err)
	}

	db, err = sql.Open("mysql", dsn)
	if err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /article/", createArticle)
	mux.HandleFunc("GET /article/{limit}/{offset}", listArticles)
	mux.HandleFunc("GET /article/{id}", getArticle)
	mux.HandleFunc("PUT /article/{id}", updateArticle)
	mux.HandleFunc("DELETE /article/{id}", deleteArticle)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	log.Println("listening on :" + port)
	log.Fatal(http.ListenAndServe(":"+port, cors(mux)))
}
