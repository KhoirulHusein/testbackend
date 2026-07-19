# Test Backend - Sharing Vision (Post Article)

Microservice CRUD article. Go (stdlib `net/http`) + MySQL + golang-migrate.

## Menjalankan (lokal)

Butuh Go 1.22+ dan MySQL yang jalan di lokal.

```sh
mysql -uroot -e "CREATE DATABASE IF NOT EXISTS article"
go run .
```

App di `http://localhost:8080`. Migration otomatis dijalankan saat start. Default koneksi `root` tanpa password di `127.0.0.1:3306` — kalau beda, override via env:

```sh
DB_DSN='user:pass@tcp(127.0.0.1:3306)/article?multiStatements=true' go run .
```

## Hosting (Vercel)

API ini bisa di-deploy ke Vercel (preset Go, mode server), dengan MySQL gratis dari [TiDB Cloud Serverless](https://tidbcloud.com):

1. Buat cluster serverless di TiDB Cloud (gratis), jalankan `CREATE DATABASE article;` di SQL editor-nya, catat host/user/password
2. Import repo ini di vercel.com (preset **Go**), tambah env var `DB_DSN` = `<user>:<pass>@tcp(<host>:4000)/article?tls=true`, deploy

Migration ter-embed di binary dan jalan otomatis saat start, jadi tidak ada langkah setup tabel manual.

## Struktur

- `main.go` — seluruh service: migration (embedded) + endpoint + validasi
- `migrations/` — migration `posts` (golang-migrate)
- `manual.sql` — SQL manual pembuatan database & tabel (soal 1)
- `postman_collection.json` — import ke Postman, 5 request siap pakai

## Endpoint

| Method | URL | Deskripsi |
|--------|-----|-----------|
| POST | `/article/` | Buat article |
| GET | `/article/<limit>/<offset>` | List article dengan paging |
| GET | `/article/<id>` | Detail article |
| PUT | `/article/<id>` | Ubah article |
| DELETE | `/article/<id>` | Hapus article |

Validasi (create & update): title min 20 karakter, content min 200, category min 3, status wajib `publish`/`draft`/`thrash`. Gagal validasi → 400 dengan detail per field.
