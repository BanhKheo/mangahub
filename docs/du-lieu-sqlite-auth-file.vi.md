# Dữ liệu, SQLite, Auth và xử lý file trong MangaHub

Tài liệu này trả lời: dữ liệu manga lấy từ đâu, cái gì nằm trong SQLite, SQLite nằm ở máy nào, các câu query nằm ở file nào, auth lưu ở đâu, và file được đọc/ghi ở đâu. Mọi đường dẫn và số dòng dưới đây lấy từ code hiện tại (nhánh `Khanh/snook`).

---

## 1. Tóm tắt trong 10 dòng

| Câu hỏi | Trả lời |
|---|---|
| Dữ liệu manga lấy từ đâu? | Hai file JSON seed: `data/manga.json` (nhập tay) và `data/mangadex.json` (tải từ API MangaDex bằng tool `cmd/mangadex-import`). |
| Seed đi vào đâu? | Catalog Service nạp vào SQLite `catalog.db`, **chỉ khi bảng `manga` đang rỗng**. |
| Có **hai** file SQLite, không phải một | `catalog.db` (chỉ bảng `manga`) và `mangahub.db` (bảng `users`, `user_library`, `reading_history`). |
| Vậy SQLite chỉ lưu manga? | Không. Manga ở `catalog.db`. **Auth/tài khoản, thư viện, lịch sử đọc ở `mangahub.db`**. |
| SQLite nằm trên máy người dùng? | **Không phải máy của người dùng cuối.** Nó nằm trên máy chạy server (`mangahub-server`/Docker). Người dùng chỉ có file config CLI `~/.mangahub/<profile>.json` (chứa token). Khi bạn tự chạy cả server lẫn client trên laptop (demo) thì tình cờ cùng một máy. |
| Ảnh trang truyện/ảnh bìa? | **Không lưu** vào SQLite hay đĩa. Server tải từ MangaDex lúc cần, giữ tạm trong RAM (tối đa 96 MB). |
| Mật khẩu? | Băm bcrypt, lưu cột `users.password_hash`. Không lưu mật khẩu thô. |
| Token đăng nhập? | JWT HS256, **không lưu trong DB**. Server chỉ ký và kiểm tra. Client giữ (CLI: file JSON; web: bộ nhớ trang). |

---

## 2. Dữ liệu manga lấy từ đâu

```
MangaDex API  ──(go run ./cmd/mangadex-import)──►  data/mangadex.json ─┐
(api.mangadex.org)                                                      ├─► Catalog Service ─► catalog.db (bảng manga)
viết tay                                           data/manga.json   ───┘   (chỉ khi catalog rỗng)
```

1. **Tool import** `cmd/mangadex-import/main.go` gọi `https://api.mangadex.org`, lấy manga phổ biến, đổi sang format của MangaHub (`convert.go`), bỏ các manga đã có trong `data/manga.json`, rồi ghi ra `data/mangadex.json` (`os.WriteFile`, dòng 75). Đây là bước chạy tay một lần, không chạy khi server khởi động.
2. **Seed** `pkg/catalogseed/seed.go` `LoadDir()` (dòng 19): đọc **mọi file `*.json`** trong thư mục `data/` (`filepath.Glob` + `os.ReadFile`), parse JSON, kiểm tra hợp lệ bằng `Validate()` (id dạng `abc-def`, có title, status hợp lệ…), bỏ phần tử lỗi/trùng id và trả về danh sách cảnh báo.
3. **Nạp vào DB** `backend/catalog/bootstrap.go` `Bootstrap()` (dòng 13): gọi `store.Count()`; nếu đã có manga thì **bỏ qua seed** ("catalog is the source of truth"), nếu rỗng thì gọi `store.InsertMissing()`. Hệ quả quan trọng: sửa `data/*.json` sau lần chạy đầu **không có tác dụng**, trừ khi xoá `catalog.db`.
4. Gọi từ `backend/catalog/server.go:84` khi Catalog Service khởi động. Thư mục seed cấu hình bằng `MANGAHUB_DATA_DIR` (mặc định `data`).

Ngoài ra, lúc đang chạy, server còn lấy dữ liệu **trực tiếp từ MangaDex** (không qua SQLite) cho phần đọc truyện, xem mục 6.

---

## 3. Có hai file SQLite

Spec v3 tách backend thành 2 process, mỗi process sở hữu một file DB riêng và **không đọc bảng của nhau**. Backend lấy thông tin manga qua gRPC (`localhost:9092`).

| File DB | Process sở hữu | Biến môi trường | Mặc định | Bảng |
|---|---|---|---|---|
| `catalog.db` | Catalog Service (`cmd/catalog`) | `MANGAHUB_CATALOG_DB_PATH` | `catalog.db` (cwd) | `manga` |
| `mangahub.db` | Gin backend (`cmd/backend`) | `MANGAHUB_DB_PATH` | `mangahub.db` (cwd) | `users`, `user_library`, `reading_history` |

Cấu hình ở `backend/config/config.go:32-40`. Trong Docker, hai file nằm ở volume riêng `catalog-db` và `backend-db` (`docker-compose.yml`, `Dockerfile:13-20`, đường dẫn `/app/db/*.db`). `.gitignore` bỏ qua `*.db`, `*.db-wal`, `*.db-shm`, nên DB không bị commit.

Driver: `modernc.org/sqlite` (thuần Go, không cần CGO). Mở DB tại `backend/internal/sqlitedb/sqlitedb.go:32`, với `foreign_keys=ON`, `busy_timeout=5000`, `journal_mode=WAL`, `_txlock=immediate`. Chế độ WAL sinh thêm file `*.db-wal` và `*.db-shm` cạnh file chính.

### 3.1. Bảng `manga` (catalog.db) - `backend/catalog/store.go:23`

| Cột | Ghi chú |
|---|---|
| `id` TEXT PK | slug, ví dụ `one-piece` |
| `title`, `author`, `description` | |
| `genres` TEXT | **mảng JSON dạng chuỗi**, truy vấn bằng `json_each()` |
| `status` | ongoing / completed / ... |
| `total_chapters` INTEGER | |
| `cover_url` | URL ảnh bìa MangaDex (chỉ lưu URL) |
| `added_at`, `updated_at` | thêm bằng migration (`store.go:37-42`) |

### 3.2. Bảng `users` (mangahub.db) - `backend/core/store/db.go:17`

`id`, `username` (UNIQUE, NOCASE), `email` (UNIQUE, NOCASE), `password_hash`, `role` (`user`/`admin`), `created_at`.

### 3.3. Bảng `user_library` - `db.go:26`

Khoá chính `(user_id, manga_id)` nên không trùng. Cột `status`, `current_chapter`, `rating`, `version` (tăng 1 mỗi lần đổi để client sắp xếp cập nhật), `updated_at`. **`manga_id` chỉ là TEXT, không có FOREIGN KEY sang `manga`** vì bảng đó ở file DB khác; tiêu đề và số chương lấy từ Catalog qua gRPC.

### 3.4. Bảng `reading_history` - `db.go:37`

`user_id`, `manga_id`, `chapter_id` (UUID chương MangaDex), `chapter` (nhãn), `read_at` (Unix giây). Giữ tối đa 50 chương mỗi user (`HistoryLimit`).

---

## 4. Bản đồ các câu query

### 4.1. Catalog (manga) - `backend/catalog/store.go`

| Hàm | Dòng | SQL làm gì |
|---|---|---|
| `Search` | 88 | `SELECT COUNT(*)` rồi `SELECT ... FROM manga WHERE ... ORDER BY ... LIMIT ? OFFSET ?`. Lọc theo `lower(title/author) LIKE`, `id LIKE`, thể loại `EXISTS(... json_each(genres))`, `status`, chữ cái đầu. Sắp xếp theo map `orderBy` (dòng 79). |
| `Get` | 152 | `SELECT ... FROM manga WHERE id = ?` |
| `InsertMissing` | 162 | `INSERT OR IGNORE INTO manga` trong một transaction (dùng cho seed) |
| `UpdateChapters` | 188 | `SELECT` rồi `UPDATE manga SET total_chapters, updated_at`. Chặn giảm số chương (`ErrChaptersDown`) và series đã `completed`/`cancelled` (`ErrSeriesClosed`) |
| `Related` | 223 | Subquery đếm thể loại chung bằng `json_each`, loại các id trong thư viện người dùng |
| `Count` | 267 | `SELECT COUNT(*) FROM manga` |

Lớp gọi store: `backend/catalog/service.go` (gRPC handler), `UpdateChapters` ở dòng 117.

### 4.2. Tài khoản - `backend/core/store/accounts.go`

| Hàm | Dòng | SQL |
|---|---|---|
| `Create` | 34 | `INSERT INTO users ... RETURNING id, created_at` |
| `UsernameTaken` / `EmailTaken` | 53 / 57 | `SELECT 1 FROM users WHERE username = ?` / `email = ?` |
| `FindByLogin` | 71 | `SELECT ... FROM users WHERE username = ? OR email = ?` |
| `FindByID` | 83 | `SELECT ... FROM users WHERE id = ?` |
| `EnsureAdmin` | 94 | `INSERT OR IGNORE INTO users ... 'admin'` |

### 4.3. Thư viện - `backend/core/store/library.go`

`List` (42), `Entry` (66), `AddEntry` (77), `UpdateEntry` (89, `version = version + 1`), `RemoveEntry` (104), `Followers` (117, lấy user theo dõi một manga để gửi thông báo chương mới).

### 4.4. Lịch sử đọc - `backend/core/store/history.go`

`List` (32), `Record` (54, xoá rồi insert để đẩy lên đầu, rồi cắt còn 50), `Clear` (82).

> Toàn bộ SQL của project chỉ nằm ở 4 file `store*` ở trên cùng `backend/internal/sqlitedb/sqlitedb.go` (mở DB, migration) và `backend/core/store/db.go` (schema + chuyển dữ liệu từ bảng cũ `user_progress`). Không có SQL rải rác ở handler.

---

## 5. Auth

### 5.1. Lưu ở đâu

- **Mật khẩu**: `users.password_hash` trong `mangahub.db`, băm bằng **bcrypt** (`backend/auth/password.go`). Không có mật khẩu thô nào được lưu.
- **Token**: **không lưu trong DB**. Đây là JWT HS256 có chữ ký, mang `uid`, `username`, `role`, hạn 24 giờ (`backend/auth/token.go`, `TokenTTL`). Server chỉ cần khoá bí mật `MANGAHUB_JWT_SECRET` để kiểm tra. Mặc định là `mangahub-dev-secret` (`config.go:43`); khi triển khai thật phải đổi.
- **Admin mặc định**: tạo lúc backend khởi động nếu chưa có (`core.go:74-79`, `EnsureAdmin`), tài khoản `admin` / mật khẩu `admin123` (đổi bằng `MANGAHUB_ADMIN_USER`, `MANGAHUB_ADMIN_PASSWORD`).

### 5.2. Luồng

| Bước | File |
|---|---|
| Đăng ký: validate, kiểm tra trùng, bcrypt, `INSERT`, phát token | `backend/core/auth.go:28` `Register` |
| Đăng nhập: `FindByLogin`, `bcrypt.Compare`, phát token. Sai user và sai mật khẩu trả cùng một lỗi để không lộ username tồn tại | `core/auth.go:72` `Login` |
| Làm mới token (đọc lại user để role/xoá tài khoản có hiệu lực) | `core/auth.go:91` `Refresh` |
| Route HTTP `/auth/register,login,me,refresh` | `backend/httpserver/auth/routes.go`, `handler.go` |
| Middleware đọc `Authorization: Bearer <jwt>` | `backend/httpserver/auth/middleware.go:16` `Require`, `:31` `Optional` |
| Kiểm tra role trong gRPC | `backend/internal/rpc/authorization.go:28` `RequireRole` |
| Catalog chỉ yêu cầu token cho `UpdateChapters`, các lệnh đọc mở | `backend/catalog/interceptors.go:14-25` |

Khi admin phát hành chương, backend tự ký một **token service** (`uid 0`, role `service`, `backend/core/core.go:135` `serviceContext`) và gắn vào metadata gRPC `authorization` (`pkg/grpcclient/client.go:45` `WithToken`). Catalog dùng chung secret nên xác minh được token đó, và `UpdateChapters` chỉ nhận role `service` hoặc `admin` (`backend/catalog/service.go:118`).

### 5.3. Phía client giữ token ở đâu

| Client | Nơi giữ | File |
|---|---|---|
| CLI `mangahub` | `~/.mangahub/<profile>.json` (Windows: `C:\Users\<tên>\.mangahub\default.json`), quyền `0600`, thư mục `0700`. Có `http_url`, `grpc_addr`, `tcp_addr`, `udp_addr`, `device`, `username`, **`token`** | `frontend/cli/config.go:41-78` |
| Web UI | Token nằm trong đối tượng `session` của JS (`static/app.js`) và gửi qua header `Authorization` (`frontend/web/static/api/http.js:37`). `localStorage` chỉ lưu tên đăng nhập gần nhất, kiểu xem grid/list, ngôn ngữ đọc, **lịch sử đọc của khách** và thông báo chương mới (`history/history.js`, `notify/store.js`, `auth/view.js:85`) |
| TUI | Dùng client HTTP riêng, `frontend/tui/client/` |

Vậy "dữ liệu nằm trên máy người dùng" chỉ đúng cho: file config CLI và `localStorage` của trình duyệt. Còn tài khoản, thư viện, lịch sử đọc của thành viên nằm ở `mangahub.db` bên server.

---

## 6. File được đọc / ghi ở đâu

| Việc | Code | Ghi chú |
|---|---|---|
| Đọc seed `data/*.json` | `pkg/catalogseed/seed.go:27` (`os.ReadFile`) | Chạy lúc Catalog khởi động, chỉ khi DB rỗng |
| Ghi seed từ MangaDex | `cmd/mangadex-import/main.go:75` | Tool chạy tay |
| Đọc `data/manga.json` để tránh trùng | `cmd/mangadex-import/main.go:29` | |
| Ghi `data/practice/quotes.json` | `cmd/scrape-practice/main.go:49-53` | Bài tập scrape, không liên quan manga |
| Đọc/ghi config CLI | `frontend/cli/config.go:55,73,77` | Có token, chmod 0600 |
| Mở/ghi SQLite | `backend/internal/sqlitedb/sqlitedb.go:34` (`sql.Open("sqlite", ...)`) | Hai file `.db` (+ `-wal`, `-shm`) |
| Phục vụ web UI | `frontend/web/embed.go:6` (`//go:embed static`) và `backend/httpserver/static.go` | HTML/JS **nhúng vào binary**, không đọc từ đĩa lúc chạy |
| Ảnh bìa, ảnh trang truyện | `backend/httpserver/reader/mangadex.go` + `cache.go` | Không ghi đĩa. Fetch từ MangaDex, cache RAM (`newImageCache(96 << 20)`, dòng 125) |

### Luồng đọc truyện (không đi qua SQLite)

```
Trình duyệt ─► /reader/manga/:id/chapters ─► handler.go:72
                                               └► mangadex.Title(): tìm id MangaDex từ cover_url hoặc search theo title (cache bộ nhớ)
                                               └► mangadex.Chapters(): gọi api.mangadex.org, cache feed trong RAM
Trình duyệt ─► /reader/chapters/:chapter       ─► cần đăng nhập (route có `require`, handler.go:33)
Trình duyệt ─► /reader/chapters/:chapter/pages/:n ─► mangadex.Page(): tải ảnh, cache RAM, trả về qua chính server
```

Server làm proxy vì MangaDex chặn trình duyệt tải ảnh trực tiếp (xem comment đầu `mangadex.go`). Client **không** được gửi URL tuỳ ý, chỉ gửi id manga hoặc id chương + số trang, nên không dùng được như open proxy. Giới hạn 5 request/giây tới `api.mangadex.org`.

---

## 7. Tóm tắt "cái gì ở đâu"

| Dữ liệu | Nơi lưu | Máy nào |
|---|---|---|
| Danh sách manga, số chương | `catalog.db` bảng `manga` | Máy chạy server |
| Tài khoản, hash mật khẩu, role | `mangahub.db` bảng `users` | Máy chạy server |
| Thư viện + tiến độ đọc của user | `mangahub.db` bảng `user_library` | Máy chạy server |
| Lịch sử đọc của thành viên | `mangahub.db` bảng `reading_history` | Máy chạy server |
| Token JWT | Không lưu DB; CLI giữ trong `~/.mangahub/*.json` | Máy người dùng |
| Lịch sử đọc của khách, thông báo, tuỳ chọn UI | `localStorage` trình duyệt | Máy người dùng |
| Ảnh bìa/trang truyện | Không lưu; cache RAM server 96 MB | Máy chạy server |
| Seed ban đầu | `data/*.json` trong repo | Repo |

## 8. Các điểm cần biết

1. **Sửa `data/*.json` không cập nhật DB đã có.** Muốn nạp lại phải xoá `catalog.db` (và `-wal`, `-shm`) rồi chạy lại Catalog.
2. **Mất `mangahub.db` là mất toàn bộ tài khoản và thư viện**; mất `catalog.db` thì chỉ cần seed lại (nhưng mất các lần cập nhật số chương lúc chạy).
3. **`user_library.manga_id` không có khoá ngoại**, nên backend tự hỏi Catalog xem manga có tồn tại khi thêm vào thư viện (`core/library.go:86`).
4. **Secret mặc định `mangahub-dev-secret` và admin `admin123` chỉ phù hợp demo.** Đặt `MANGAHUB_JWT_SECRET` và `MANGAHUB_ADMIN_PASSWORD` khi chạy thật.
5. Hai process phải chia sẻ **cùng** `MANGAHUB_JWT_SECRET`, nếu không Catalog từ chối token khi gọi `UpdateChapters`.

---

## 9. SQLite khác PostgreSQL / MySQL thế nào

| | SQLite | PostgreSQL / MySQL |
|---|---|---|
| Kiến trúc | **Thư viện nhúng** trong chương trình, không có process DB riêng | **Server riêng**, app kết nối qua mạng (TCP, port 5432/3306) |
| Lưu ở | Một file (`mangahub.db`) | Thư mục dữ liệu do server quản lý |
| Cài đặt | Không cần cài, không cấu hình | Cài server, tạo database, user, mở port |
| User/mật khẩu DB | Không có. Ai đọc được file là đọc được DB | Có user, phân quyền, TLS |
| Ghi đồng thời | **Một writer tại một thời điểm** (khoá cả file). Đọc song song được (nhờ WAL) | Nhiều writer cùng lúc (khoá theo dòng, MVCC) |
| Nhiều máy dùng chung | Không | Có |
| Kiểu dữ liệu | Lỏng (INTEGER, TEXT, REAL, BLOB) | Chặt, nhiều kiểu (JSONB, array, UUID…) |
| Backup | Copy file | `pg_dump`, replication |

Áp vào project: `sql.Open("sqlite", ...)` mở thẳng file trong process Go, không có server DB. Vì một file chỉ nên có một process ghi, project tách **hai file** cho hai service. Cột `genres` lưu JSON dạng chuỗi và truy vấn bằng `json_each()`, trong khi Postgres sẽ dùng kiểu mảng hoặc JSONB.

Nếu chuyển sang Postgres: đổi driver và chuỗi kết nối trong `sqlitedb.go`, sửa SQL đặc thù SQLite (`INSERT OR IGNORE` thành `ON CONFLICT DO NOTHING`, `strftime` thành `EXTRACT(EPOCH ...)`, `json_each` thành `jsonb_array_elements_text`, `?` thành `$1`).

---

## 10. Câu hỏi thầy có thể hỏi

**Dữ liệu manga**

1. **Dữ liệu manga lấy từ đâu?**
   Từ hai file JSON trong `data/`: `manga.json` viết tay và `mangadex.json` tải từ API MangaDex bằng `cmd/mangadex-import`. Catalog Service nạp vào SQLite lúc khởi động nếu bảng rỗng.

2. **Sửa file `data/manga.json` thì web có đổi không?**
   Không, nếu `catalog.db` đã có dữ liệu. Seed chỉ chạy khi bảng `manga` rỗng. Phải xoá `catalog.db` rồi chạy lại.

3. **Vì sao chỉ seed khi DB rỗng mà không seed mỗi lần khởi động?**
   Vì admin có thể cập nhật số chương lúc chạy. Seed lại sẽ ghi đè các cập nhật đó. Sau lần đầu, DB là nguồn dữ liệu chính.

4. **Seed gặp dòng JSON sai thì sao?**
   `catalogseed.Validate()` bỏ dòng đó, ghi cảnh báo vào log và tiếp tục với các dòng khác. Id trùng cũng bị bỏ.

5. **Ảnh bìa và ảnh trang truyện có lưu vào DB không?**
   Không. DB chỉ lưu `cover_url`. Ảnh được server tải từ MangaDex khi cần và cache trong RAM tối đa 96 MB.

6. **Vì sao trình duyệt không tải ảnh trực tiếp từ MangaDex?**
   MangaDex chặn yêu cầu ảnh từ trang web khác (anti-bot). Server tải giúp và trả về qua `/reader/...`.

**SQLite**

7. **Project có mấy database?**
   Hai file SQLite: `catalog.db` (bảng `manga`) và `mangahub.db` (`users`, `user_library`, `reading_history`).

8. **Vì sao tách hai file?**
   Mỗi service sở hữu dữ liệu của mình (database-per-service). Backend không đọc thẳng bảng `manga` mà hỏi Catalog qua gRPC. SQLite cũng không hợp để hai process cùng ghi một file.

9. **SQLite nằm trên máy người dùng phải không?**
   Không. Nó nằm trên máy chạy server. Máy người dùng chỉ có file config CLI chứa token và `localStorage` của trình duyệt.

10. **Vì sao chọn SQLite mà không chọn PostgreSQL?**
    Không cần cài server DB, chỉ cần `go run` là chạy, dễ demo và chấm bài. Quy mô đồ án nhỏ, một server, ít ghi đồng thời nên SQLite đủ dùng.

11. **Nhược điểm của SQLite trong project này?**
    Chỉ một writer tại một thời điểm, không chia sẻ được cho nhiều server, không có phân quyền ở tầng DB, không scale ngang.

12. **WAL là gì, tại sao bật?**
    Write-Ahead Logging: thay đổi ghi vào file `-wal` trước rồi gộp vào DB sau. Người đọc không bị chặn khi có người đang ghi.

13. **`busy_timeout=5000` để làm gì?**
    Khi DB đang bị khoá ghi, câu lệnh khác chờ tối đa 5 giây thay vì báo lỗi `database is locked` ngay.

14. **Có chống SQL injection không?**
    Có. Mọi giá trị người dùng đều truyền qua tham số `?`, không nối chuỗi. Chỗ ghép SQL động (`ORDER BY`) chỉ lấy từ map `orderBy` cố định. Ký tự `%` và `_` trong tìm kiếm được escape (`escapeLike`).

15. **Làm sao chống một user thêm một manga vào thư viện hai lần?**
    Khoá chính `(user_id, manga_id)` của `user_library`. Lần thêm thứ hai vi phạm ràng buộc và trả lỗi 409 Conflict.

16. **Vì sao `user_library.manga_id` không có foreign key sang bảng `manga`?**
    Vì hai bảng nằm ở hai file DB khác nhau. Backend tự hỏi Catalog qua gRPC xem manga có tồn tại trước khi thêm.

17. **Cột `version` trong `user_library` dùng làm gì?**
    Tăng 1 mỗi lần cập nhật. Client nhận cập nhật qua TCP chỉ áp bản có version mới hơn, nên tin đến trễ không ghi đè tin mới.

18. **Transaction được dùng ở đâu?**
    `InsertMissing` (seed), `UpdateChapters` (đọc rồi ghi số chương) và `History.Record` (xoá, chèn, cắt còn 50 dòng). Tất cả hoặc thành công hết, hoặc không thay đổi gì.

**Auth**

19. **Mật khẩu lưu như thế nào?**
    Băm bằng bcrypt, lưu ở `users.password_hash`. Không lưu mật khẩu gốc.

20. **Vì sao dùng bcrypt mà không dùng MD5/SHA256?**
    bcrypt chậm có chủ đích và có salt ngẫu nhiên, nên dò mật khẩu bằng brute force hay bảng tra sẵn (rainbow table) rất tốn công.

21. **Token có lưu trong DB không?**
    Không. JWT tự chứa thông tin (`uid`, `username`, `role`, hạn dùng) và có chữ ký HMAC-SHA256. Server chỉ cần secret để kiểm tra.

22. **Nhược điểm của việc không lưu token?**
    Không thu hồi token ngay được. Token còn hiệu lực tới khi hết hạn (24 giờ). `Refresh` có đọc lại user nên token mới phản ánh role mới.

23. **Đăng nhập sai username và sai mật khẩu báo lỗi giống nhau, vì sao?**
    Để kẻ tấn công không biết username nào tồn tại.

24. **Token được gửi lên server như thế nào?**
    HTTP: header `Authorization: Bearer <jwt>`. TCP/UDP/WebSocket: trong tin nhắn đầu tiên (`auth`, `subscribe`, `join`). gRPC: metadata `authorization`.

25. **Nếu đổi `MANGAHUB_JWT_SECRET` thì sao?**
    Mọi token cũ hết hiệu lực, người dùng phải đăng nhập lại. Catalog và backend phải dùng cùng secret.
