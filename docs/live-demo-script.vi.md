# Script live demo MangaHub (10 phút)

Tổng thời gian mỗi team: **10 phút** = slide ~1 phút + demo ~6 phút + hỏi đáp ~3 phút.
Cả hai thành viên phải có mặt và cùng trả lời. Giảng viên có thể yêu cầu sửa nhỏ hoặc tìm lỗi.

Demo dùng **TUI `tview`** (`go run ./cmd/tui`). Mọi phím, câu thông báo và số chương dưới đây khớp với code hiện tại. Bộ test [tests/e2e/tui_test.go](../tests/e2e/tui_test.go) chạy đúng các thao tác này trên màn hình giả lập.

---

## 1. Tài khoản và dữ liệu demo

Quy tắc của backend: username 3–30 ký tự (chữ, số, `_`), email hợp lệ, mật khẩu 8–72 ký tự có **ít nhất một chữ và một số**.

| Tài khoản | Email | Mật khẩu | Dùng ở | Vai trò |
|---|---|---|---|---|
| `alice` | `alice@example.com` | `alice2026` | T3 và T4 | Hai phiên cùng user: TCP, UDP, chat `general` |
| `bob` | `bob@example.com` | `bob2026x` | T5 | User khác: không nhận TCP của alice, chưa subscribe UDP, ở phòng chat `naruto` |
| `admin` | (có sẵn) | `admin123` | T6 | Phát hành chương mới. Backend tạo lúc khởi động lần đầu |

| Manga id | Trạng thái | Tổng chương | Dùng để |
|---|---|---|---|
| `one-piece` | ongoing | 1160 → **1161** sau khi release | TCP, UDP, nhập sai |
| `frieren` | ongoing | 145 | Thêm vào thư viện ở bước HTTP |
| `naruto` | completed | 700 | Phòng chat của bob; tìm khi catalog đang dừng |

---

## 2. Giao diện TUI

```
 MangaHub │ alice  F2 Manga   F3 Library   F4 Chat   F5 Notifications   F1 Help     ← thanh tab
┌──────────────────────────────────────────────────────────────────────────────┐
│                         nội dung màn hình hiện tại                           │
└──────────────────────────────────────────────────────────────────────────────┘
 18:02:11 NEW CHAPTER (UDP): One Piece chapter 1161 is out!                         ← dòng thông báo
 HTTP ● ok │ Catalog(gRPC) ● ok │ TCP ● sess_… (2 sessions) │ UDP ● subscribed │ WS ● #general
```

Thanh trạng thái luôn ở dưới cùng, chấm xanh là kết nối sống, đỏ là mất. TUI hỏi `/api/health` mỗi 3 giây, nên khi catalog dừng thì chữ `Catalog(gRPC)` chuyển đỏ.

### Phím

| Phím | Tác dụng |
|---|---|
| `F1` … `F5` (hoặc `Alt+1` … `Alt+5`) | Help, Manga, Library, Chat, Notifications |
| `Tab` / `Shift+Tab` | Chuyển ô / nút |
| `↑` `↓`, `Enter` | Chọn dòng, bấm |
| `Esc` | Quay lại, đóng hộp thoại |
| `Ctrl+L` / `Ctrl+C` | Đăng xuất / thoát |

> **Terminal của VS Code chiếm phím F1.** Demo trong Windows Terminal, hoặc dùng `Alt+số`.

| Màn hình | Thao tác |
|---|---|
| Login | Thứ tự ô: `Username` → `Password` → `Email (register only)` → `[Login]` `[Register]` `[Quit]`. Đăng nhập thì để trống Email |
| Manga (F2) | Gõ vào `Search`, `Enter`. Có kết quả thì con trỏ nhảy xuống bảng; `↑↓`, `Enter` mở chi tiết. `/` quay lại ô Search |
| Chi tiết | `a` thêm vào thư viện (hộp chọn status: `←→`/`Tab` rồi `Enter`), `u` cập nhật chương, `r` release (chỉ admin), `Esc` quay lại |
| Library (F3) | Cột Title, Status, Chapter, Total, Version, Updated. `u` nhập chương (ô có sẵn số cũ: `Ctrl+U` xóa, gõ số mới, `Enter`), `s` đổi status, `g` tải lại |
| Chat (F4) | Lần đầu tự vào `general`. Con trỏ ở ô `>`: gõ rồi `Enter` để gửi. `Tab` đi qua danh sách phòng → ô `Go to:` (gõ manga id bất kỳ) → ô tin nhắn |
| Notifications (F5) | Nút `Subscribe`/`Unsubscribe` (`Enter` hoặc `s`), bên dưới là danh sách thông báo kèm giờ nhận |

---

## 3. Chuẩn bị (xong trước giờ của team, không tính vào 10 phút)

### 3.1 Khởi động server

**Cách 1: Docker Compose** (2 container: `catalog`, `backend`). TUI vẫn chạy trên máy (T3–T5).

```powershell
docker compose build        # làm trước ngày demo, lần đầu chậm
docker compose down -v      # xóa dữ liệu cũ của cả hai database
docker compose up -d
docker compose ps           # catalog và backend đều Up
```

**Cách 2: ba lệnh `go run`** (dự phòng, hoặc khi UDP qua Docker không tới TUI):

```powershell
Remove-Item mangahub.db*, catalog.db* -ErrorAction SilentlyContinue   # dữ liệu sạch: One Piece về 1160
go run ./cmd/catalog     # T1: gRPC :9092
go run ./cmd/backend     # T2: HTTP :8080, TCP :9090, UDP :9091
```

Rủi ro cần thử trước:
- **UDP qua Docker Desktop trên Windows** có thể đổi địa chỉ nguồn của datagram, làm thông báo không tới TUI. Chạy thử bước UDP bằng Compose ít nhất một lần. Không được thì dùng Cách 2.
- Dừng container bằng `docker compose stop`, không dùng `kill`, vì compose đặt `restart: unless-stopped`.
- Catalog chỉ nạp `data/*.json` khi database trống. Sau mỗi lần tập, xóa database (lệnh `down -v` hoặc `Remove-Item` ở trên) để One Piece quay về 1160.

### 3.2 Cửa sổ

| Cửa sổ | Vai trò | Lệnh |
|---|---|---|
| T1 | Catalog Service gRPC `:9092` | `go run ./cmd/catalog` (bỏ qua nếu dùng Compose) |
| T2 | Backend Gin + TCP + UDP + WS | `go run ./cmd/backend` (bỏ qua nếu dùng Compose) |
| T3 | TUI **alice** phiên 1 | `go run ./cmd/tui -device laptop` |
| T4 | TUI **alice** phiên 2 | `go run ./cmd/tui -device phone` |
| T5 | TUI **bob** | `go run ./cmd/tui -device bob-pc` |
| T6 | PowerShell điều khiển | xem 3.4 |

Build sẵn một lần cho nhanh: `go build -o bin/ ./cmd/catalog ./cmd/backend ./cmd/tui`, rồi chạy `.\bin\tui.exe`. Xếp T3, T4, T5 cạnh nhau, mỗi cửa sổ rộng ít nhất 100 cột.

### 3.3 Đăng ký, đăng nhập và dữ liệu ban đầu

**T3: đăng ký alice**
1. Con trỏ đang ở `Username`: gõ `alice`.
2. `Tab` → `Password`: gõ `alice2026`.
3. `Tab` → `Email`: gõ `alice@example.com`.
4. `Tab` `Tab` đến `[Register]`, `Enter`. Thấy `Logged in as alice (user)…`, TUI vào màn hình Manga, thanh trạng thái có `TCP ● sess_…`.
5. `F5`, `Enter` trên nút `Subscribe`. Thanh trạng thái: `UDP ● subscribed`.
6. `F2`, bấm `/`, gõ `one piece`, `Enter`, rồi `Enter` để mở chi tiết.
7. `a`, bấm `→` một lần để chọn `reading`, `Enter`. Thấy `Added One Piece to your library (reading).`
8. `F3`, `u`, `Ctrl+U`, gõ `1095`, `Enter`. Thấy `Saved One Piece: chapter 1095, reading (version 2)…`
9. `F4`: tự vào `#general`.
10. Trước giờ demo: `F2` để T3 ở màn hình Manga.

**T4: alice phiên 2**
1. Gõ `alice`, `Tab`, gõ `alice2026`, `Tab` `Tab` đến `[Login]`, `Enter`.
2. `F5`, `Enter` (subscribe).
3. `F4` để vào `#general`.
4. `F3`: thấy One Piece chương 1095. **Để T4 ở màn hình Library.**

**T5: đăng ký bob**
1. Gõ `bob`, `Tab`, `bob2026x`, `Tab`, `bob@example.com`, `Tab` `Tab`, `Enter` ở `[Register]`.
2. **Không** subscribe UDP.
3. `F4` (tự vào `general`), `Tab` để vào danh sách phòng, `Tab` lần nữa để tới ô `Go to:`, gõ `naruto`, `Enter`. Thấy `Joined #naruto.`
4. `F3`: thư viện trống. Để T5 ở màn hình Library.

### 3.4 Release ở T6 (PowerShell)

Trong PowerShell 5.1, `curl` là alias của `Invoke-WebRequest`, nên dùng `Invoke-RestMethod`:

```powershell
# Chạy trước giờ demo: lấy token admin (hạn 24 giờ)
$t = (Invoke-RestMethod -Method Post -Uri http://localhost:8080/api/auth/login `
      -ContentType 'application/json' -Body '{"username":"admin","password":"admin123"}').token

# Chép sẵn dòng này, CHƯA bấm Enter. Bấm ở bước UDP.
Invoke-RestMethod -Method Post -Uri http://localhost:8080/api/admin/manga/one-piece/release -Headers @{Authorization="Bearer $t"}
```

Kết quả là One Piece với `total_chapters : 1161`.

Muốn release ngay trong TUI: mở thêm một TUI, đăng nhập `admin` / `admin123`, `F2`, mở One Piece, bấm `r`, `Enter` ở `Release`.

### 3.5 Checklist cuối

- [ ] `docker compose ps` (hoặc T1, T2) chạy, log không có lỗi.
- [ ] T3: alice, `UDP ● subscribed`, `WS ● #general`, đang ở màn hình Manga.
- [ ] T4: alice, `UDP ● subscribed`, `WS ● #general`, màn hình Library thấy One Piece 1095.
- [ ] T5: bob, `UDP ● not subscribed`, `WS ● #naruto`, Library trống.
- [ ] T6: đã có `$t`, lệnh release đã chép sẵn.
- [ ] Slide 1 và 2 đang mở, font terminal đủ lớn.
- [ ] Đã chạy thử trọn kịch bản **ít nhất 2 lần** và bấm giờ.

---

## 4. Slide (~1 phút)

- **Slide 1:** số team, tên và MSSV hai thành viên, link GitHub.
- **Slide 2:** sơ đồ 3 chương trình (catalog gRPC, backend, TUI) và mỗi giao thức một dòng:

| Giao thức | Tác vụ MangaHub |
|---|---|
| HTTP (Gin) | Đăng nhập, tìm manga, thư viện, cập nhật tiến độ, release |
| gRPC | Backend gọi Catalog Service (process riêng, `catalog.db`) có deadline 3 giây |
| TCP | Đẩy tiến độ đến các phiên **khác** của cùng user |
| UDP | Thông báo chương mới đến phiên đã subscribe |
| WebSocket | Chat theo phòng (`general` hoặc manga id) |

---

## 5. Demo từng bước (~6 phút)

### Bước 1: HTTP + gRPC (0:00 → 1:00), ở T3

| # | Bấm | Thấy |
|---|---|---|
| 1 | `F2`, `/`, gõ `frieren`, `Enter` | Bảng có "Frieren: Beyond Journey's End", dòng thông báo `1 results.` |
| 2 | `Enter` | Chi tiết: tác giả, genres, status `ongoing`, `Chapters: 145`, mô tả, dòng `Not in your library.` |
| 3 | `a`, `→` chọn `reading`, `Enter` | `Added Frieren… to your library (reading).` |
| 4 | `F3` | Thư viện có One Piece (1095) và Frieren (0) |
| 5 | Chọn Frieren, `u`, `Ctrl+U`, gõ `10`, `Enter` | Frieren chương 10, `Version` tăng |

**Nói:** "TUI gọi Gin qua HTTP kèm JWT. Gin không có bảng manga: nó gọi Catalog Service qua gRPC. Catalog là process thứ ba, có database riêng."

### Bước 2: TCP (1:00 → 2:00), ở T3, nhìn T4 và T5

| # | Bấm | Thấy |
|---|---|---|
| 1 | T3: ở `F3`, chọn One Piece, `u`, `Ctrl+U`, gõ `1100`, `Enter` | T3: `Saved One Piece: chapter 1100…` |
| 2 | **Không chạm T4**, chỉ tay vào T4 | T4 tự đổi One Piece thành **1100**, `Version` tăng, dòng thông báo `Synced over TCP from http:tui: One Piece -> chapter 1100…` |
| 3 | Chỉ vào T5 | T5 (bob) không đổi gì |

**Nói:** "Backend ghi SQLite xong mới đẩy một dòng JSON `progress_updated` qua TCP đến các phiên **khác** của alice. T3 tự gửi nên không nhận lại. Bob là user khác nên không nhận. Mỗi lần lưu thì version tăng, client chỉ nhận bản mới hơn."

### Bước 3: UDP (2:00 → 3:00), ở T6, nhìn T3, T4, T5

| # | Bấm | Thấy |
|---|---|---|
| 1 | T6: `Enter` ở lệnh release đã chép sẵn | PowerShell in `total_chapters : 1161` |
| 2 | Chỉ vào T3 và T4 | Dòng thông báo: `NEW CHAPTER (UDP): One Piece chapter 1161 is out!` |
| 3 | Chỉ vào T5 | Không có gì, vì bob chưa subscribe |
| 4 | T3: `F5` | Thông báo nằm trong danh sách, có giờ nhận |

**Nói:** "Release gọi RPC `UpdateChapters` của catalog qua gRPC. Sau đó backend gửi datagram UDP `new_chapter` đến địa chỉ của các phiên đã subscribe. Client ack, mất gói thì server gửi lại tối đa 3 lần."

### Bước 4: WebSocket (3:00 → 4:00), T3, T4, T5

| # | Bấm | Thấy |
|---|---|---|
| 1 | T3: `F4`, gõ `Chapter 1161 is out!`, `Enter` | Tin hiện ở T3 và T4 (cả hai ở `#general`), dòng hệ thống báo chương mới |
| 2 | T4: `F4`, gõ `Reading it now`, `Enter` | Tin hiện ở T3 và T4 |
| 3 | T5: `F4` (đang ở `#naruto`), gõ `hello?`, `Enter` | Chỉ T5 thấy. T3, T4 không thấy, và T5 không thấy tin của `general` |
| 4 | T4: `Ctrl+C` thoát TUI, rồi T3 gõ thêm một tin | T3 thấy `alice left the chat`, vẫn gửi được, server không lỗi |

**Nói:** "Hub kiểm tra phòng của từng tin, nên phòng khác không nhận. Client ngắt kết nối thì Hub gỡ ra."

### Bước 5: Catalog lỗi (4:00 → 5:00), T6 và T3

| # | Bấm | Thấy |
|---|---|---|
| 1 | T6: `docker compose stop catalog` (hoặc `Ctrl+C` ở T1) | Catalog dừng. Sau vài giây thanh trạng thái T3 đổi thành `Catalog(gRPC) ● unavailable` |
| 2 | T3: `F2`, `/`, gõ `naruto`, `Enter` | Ngay lập tức (tối đa 3 giây): `Search failed: the catalog service is unavailable, try again shortly (HTTP 503)`. TUI vẫn bấm được |
| 3 | T3: `F3`, bấm `g` (tải lại) | Vẫn tải được vì dữ liệu user nằm ở backend. Tên manga tạm hiện bằng id, cột Total là `?` |
| 4 | T6: `docker compose start catalog` (hoặc chạy lại T1) | Thanh trạng thái xanh lại |
| 5 | T3: `F2`, `Enter` trong ô Search; rồi `F3`, `g` | Có Naruto; thư viện hiện lại tên manga |

**Nói:** "Gin gọi gRPC với deadline 3 giây (`MANGAHUB_CATALOG_TIMEOUT`). Lỗi `Unavailable` hoặc `DeadlineExceeded` được đổi thành HTTP 503. Mạng chạy trong goroutine nên TUI không treo."

### Bước 6: Persistence (5:00 → 5:40), T6 và T3

| # | Bấm | Thấy |
|---|---|---|
| 1 | T6: `docker compose restart backend` (hoặc `Ctrl+C` rồi chạy lại T2) | Backend khởi động lại |
| 2 | Nhìn T3 | `TCP ● lost…`, sau khoảng 2 giây TUI tự nối lại (`TCP ● sess_…`) và tải lại thư viện |
| 3 | T3: `F3` | One Piece **1100**, Frieren **10** vẫn còn |

**Nói:** "Tài khoản và thư viện nằm trong `mangahub.db` của backend, manga nằm trong `catalog.db`, nên dữ liệu còn sau khi khởi động lại. Catalog không nạp lại seed nên One Piece vẫn là 1161."

### Bước 7: Nhập sai (5:40 → 6:00), ở T3

| # | Bấm | Thấy |
|---|---|---|
| 1 | `F3`, chọn One Piece, `u`, `Ctrl+U`, gõ `1200`, `Enter` | `Not saved: chapter 1200 is out of range for One Piece, valid range: 0-1161 (HTTP 400)` |
| 2 | Nhìn bảng | Vẫn 1100, version không đổi |

**Nói:** "Server kiểm tra 0 ≤ chapter ≤ total_chapters bằng số chương lấy từ catalog. Tổng bây giờ là 1161 vì vừa release."

**Nếu hết giờ:** bỏ bước 6 và 7 trước (giảng viên sẽ hỏi lại ở phần hỏi đáp). **Không bỏ** bước 2, 3 và 5.

---

## 6. Hỏi đáp (~3 phút)

Chiếu **slide 3 (AI usage)** rồi **slide 4 (What we learned)**.

- Slide 3: bảng tối đa 5 dòng, các cột `AI tool | part or file | what the AI did | what you checked or changed | member`. Nếu không dùng AI thì ghi "No AI used".
- Slide 4: mỗi người 1–2 dòng, gồm một điều đã học và một lỗi thật đã tìm và sửa. Một lỗi có thể kể: race detector bắt được việc TCP `writeLoop` nối `'\n'` vào slice dùng chung giữa các client ([backend/tcp/session.go](../backend/tcp/session.go)), đã sửa bằng cách copy ra một dòng riêng.

| Chủ đề | Câu hỏi | Ý trả lời |
|---|---|---|
| TCP | Vì sao mỗi JSON một dòng? | TCP là luồng byte, cần dấu phân cách để tách message |
| TCP | Vì sao phiên gửi không nhận lại? | HTTP gửi kèm `X-Mangahub-Session`; sự kiện mang `origin_session`, server bỏ qua phiên đó ([backend/tcp/progress.go](../backend/tcp/progress.go)) |
| TCP | Một phiên ngắt thì sao? | Server dọn phiên khỏi danh sách, các phiên khác không ảnh hưởng; TUI tự nối lại sau 2 giây |
| UDP | Vì sao client chưa subscribe không nhận? | Server chỉ gửi đến địa chỉ đã ghi lúc `subscribe` |
| UDP | Mất gói thì sao? | Client ack theo `id`; server gửi lại mỗi giây, tối đa 3 lần; client bỏ bản trùng |
| gRPC | Deadline đặt ở đâu? | `MANGAHUB_CATALOG_TIMEOUT` (mặc định 3s), dùng trong [backend/core/core.go](../backend/core/core.go) và [backend/httpserver/manga/handler.go](../backend/httpserver/manga/handler.go) |
| gRPC | Ai được gọi `UpdateChapters`? | Chỉ token role `service` hoặc `admin` ([backend/catalog/interceptors.go](../backend/catalog/interceptors.go)) |
| WebSocket | Dọn client đã ngắt thế nào? | Read pump lỗi thì gửi `Unregister` vào Hub, Hub bỏ client khỏi phòng |
| TUI | Nhận dữ liệu mạng mà không làm hỏng giao diện? | Goroutine mạng gọi `app.QueueUpdateDraw`, không ghi trực tiếp vào widget ([frontend/tui/app.go](../frontend/tui/app.go)) |

Việc nhỏ có thể bị yêu cầu: từ chối chương vượt tổng ([backend/core/validation.go](../backend/core/validation.go)), đổi timeout gRPC (biến môi trường), giải thích vì sao client UDP không nhận thông báo, bỏ client WebSocket đã ngắt.

---

## 7. Sự cố và xử lý nhanh

| Sự cố | Xử lý |
|---|---|
| Cổng bị chiếm | `Get-NetTCPConnection -LocalPort 8080` tìm tiến trình của mình rồi tắt đúng tiến trình đó |
| Đăng ký báo "username already exists" (409) | Dữ liệu cũ. `docker compose down -v` (hoặc xóa `mangahub.db*`, `catalog.db*`) rồi làm lại mục 3 |
| One Piece không phải 1160 lúc bắt đầu | Catalog giữ số chương đã release. Xóa `catalog.db*` hoặc `down -v` |
| Mật khẩu bị từ chối | Phải 8–72 ký tự, có cả chữ và số |
| F1/F5 không có tác dụng | Terminal chiếm phím. Dùng `Alt+1` … `Alt+5` |
| Token admin hết hạn | Chạy lại dòng `$t = ...` |
| T5 không nhận thông báo | Đúng, vì bob chưa subscribe |
| T3/T4 không nhận UDP khi chạy Compose | Lỗi NAT của Docker Desktop. Chuyển sang Cách 2 |

---

## 8. Nộp bài

Hạn **23:59 thứ Bảy 19/12/2026** tại mục "Final Project – Submission (slides + report + GitHub link)":

- `T<số team>-slides.pdf` (ví dụ `T05-slides.pdf`)
- `REPORT.pdf`: phần AI mở đầu bằng bảng cùng cột như slide 3, liệt kê mọi chỗ dùng AI, rồi mô tả 3 lần dùng AI có ý nghĩa
- Link GitHub
