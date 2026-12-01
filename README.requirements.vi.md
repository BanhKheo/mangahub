# MangaHub — Giải thích yêu cầu đồ án

Tài liệu này giải thích bằng tiếng Việt các yêu cầu trong [IT096IIU_MangaHub_Project_Student.pdf](IT096IIU_MangaHub_Project_Student.pdf), phiên bản 3.0. PDF là đề bài chính thức và là nguồn đối chiếu khi có khác biệt. Tài liệu này mô tả những gì cần làm, không khẳng định code hiện tại đã đáp ứng các yêu cầu.

## 1. Tổng quan

- Môn học: IT096IIU — Net-Centric Programming.
- Nhóm: 2 sinh viên.
- Đồ án thay thế midterm, chiếm 30% điểm môn học.
- Thời gian triển khai dự kiến: khoảng 10–11 tuần.
- Source code, nhãn giao diện, tests và tài liệu nộp chính thức phải bằng tiếng Anh. Bản giải thích tiếng Việt này chỉ dùng để tham khảo nội bộ.

**Mục tiêu:** xây dựng một hệ thống MangaHub có đủ HTTP, TCP, UDP, WebSocket và gRPC cùng phục vụ các chức năng thực tế của ứng dụng.

MangaHub cho phép người dùng:

- Đăng ký, đăng nhập.
- Tìm kiếm manga và xem thông tin chi tiết.
- Thêm manga vào thư viện cá nhân.
- Cập nhật trạng thái đọc và chương đang đọc.
- Đồng bộ tiến độ giữa nhiều phiên đăng nhập của cùng tài khoản.
- Nhận thông báo khi có chương mới.
- Chat theo phòng thảo luận.

Ứng dụng quản lý metadata và tiến độ đọc; không cần lưu hoặc cung cấp các trang truyện có bản quyền.

## 2. Kiến trúc và công nghệ bắt buộc

Phải có **3 chương trình Go chạy độc lập**:

| Chương trình | Công nghệ bắt buộc | Nhiệm vụ |
| --- | --- | --- |
| TUI client | Go + `tview` | Giao diện tương tác trong terminal |
| Backend | Go + Gin | HTTP REST, TCP đồng bộ tiến độ, UDP thông báo, WebSocket chat; quản lý tài khoản và thư viện |
| Catalog Service | Go + `grpc-go` + Protocol Buffers | Quản lý catalog manga và phục vụ backend qua gRPC |

Backend có thể chạy các listener HTTP, TCP, UDP và WebSocket trong cùng một process. Catalog Service phải chạy ở process riêng để có giao tiếp gRPC thực sự.

```text
TUI client
  |-- HTTP/JSON --> Gin backend: tài khoản, tìm kiếm, thư viện, tiến độ
  |<-- TCP ------- Gin backend: đồng bộ tiến độ giữa các phiên
  |<-> UDP <-----> Gin backend: đăng ký/hủy đăng ký và thông báo chương mới
  |<-> WebSocket <> Gin backend: chat theo phòng
                         |
                         |-- SQLite: users, user_library
                         |
                         +-- gRPC --> Catalog Service riêng
                                          |
                                          +-- SQLite: manga
```

Các ràng buộc công nghệ:

| Thành phần | Yêu cầu |
| --- | --- |
| Go | Go 1.25 trở lên, theo toolchain của lab |
| HTTP backend | `github.com/gin-gonic/gin` |
| Giao diện | Go TUI dùng `tview` |
| Lưu trữ | SQLite qua Go `database/sql` |
| TCP và UDP | Package Go `net` |
| WebSocket | Gorilla WebSocket |
| gRPC | `grpc-go`, `.proto` và generated client/server stubs |
| Cache, nếu làm | Redis + `go-redis/v9` |

Không thể thay TUI bằng web UI hoặc menu dùng `fmt.Scan`. JSON hoặc dữ liệu trong RAM không được làm nơi lưu trữ lâu dài duy nhất. Backend không được thay lời gọi gRPC bằng gọi hàm Go trực tiếp hay đọc thẳng database catalog.

Docker, cloud deployment, message broker và nền tảng microservices không bắt buộc.

## 3. Vai trò bắt buộc của 5 giao thức

| Giao thức | Chức năng trong MangaHub | Bằng chứng cần demo |
| --- | --- | --- |
| HTTP REST | Đăng ký/đăng nhập, tìm manga, quản lý thư viện, cập nhật tiến độ | Thao tác từ TUI, dữ liệu vẫn còn sau restart |
| TCP | Đẩy tiến độ sang các phiên khác của cùng user | A đổi chương → B tự cập nhật, không polling hay refresh |
| UDP | Gửi thông báo chương mới đến client đã subscribe | Release chương → thông báo xuất hiện trong TUI |
| WebSocket | Chat trực tiếp theo phòng | A/B cùng phòng nhận tin; C khác phòng không nhận |
| gRPC | Gin gọi Catalog Service riêng | Search/details đi qua gRPC; tắt catalog trả lỗi có kiểm soát |

**TCP echo, UDP ping hoặc một gRPC calculator độc lập không được tính là hoàn thành chức năng MangaHub.** Mỗi giao thức phải nằm trong một luồng chức năng chạy được từ TUI.

## 4. Chức năng bắt buộc F01–F06

### F01 — Tài khoản và đăng nhập qua HTTP

- Đăng ký hoặc đăng nhập bằng username/password từ TUI.
- Backend kiểm tra input, lưu password đã hash trong SQLite.
- Đăng nhập thành công trả JWT.
- Thao tác được bảo vệ phải yêu cầu token hợp lệ.
- User A không được xem hoặc sửa thư viện user B.
- Demo đăng nhập đúng, sai mật khẩu và dữ liệu vẫn tồn tại sau restart.

### F02 — Tìm kiếm và chi tiết manga qua HTTP → gRPC

- TUI có danh sách manga tìm kiếm được và chọn được.
- Panel chi tiết hiển thị title, author, genres, status, total chapters, description.
- Gin cung cấp REST API nhưng lấy dữ liệu catalog qua gRPC.
- Demo tìm theo tên, chọn truyện xem chi tiết, tìm không có kết quả.
- Tắt Catalog Service và hiển thị lỗi dịch vụ có kiểm soát.

### F03 — Thư viện và tiến độ qua HTTP + TCP

- User đã xác thực được thêm manga vào thư viện và xem thư viện của mình.
- Trạng thái đọc gồm `plan-to-read`, `reading`, `completed`.
- `current_chapter` phải là số nguyên từ `0` đến `total_chapters`.
- Cập nhật tiến độ qua HTTP và ghi SQLite thành công trước khi gửi sự kiện TCP.
- Backend chỉ gửi sự kiện đến các phiên khác đang kết nối của cùng user.
- TUI nhận sự kiện phải cập nhật tiến độ trên giao diện mà không polling hoặc refresh.
- Demo hai phiên cùng tài khoản, cách ly tài khoản khác và từ chối chapter không hợp lệ.

### F04 — Thông báo chương mới qua UDP

- TUI đã đăng nhập gửi datagram UDP để subscribe; server lưu địa chỉ nhận của session.
- Có message subscribe, unsubscribe và thông báo.
- Teacher/admin kích hoạt release chương.
- Backend cập nhật số chương qua gRPC rồi gửi UDP `new_chapter` đến subscribers.
- Thông báo phải xuất hiện trong TUI, không chỉ trong backend log.
- Demo hai client subscribe nhận thông báo, một client không subscribe không nhận.
- Receiver không hoạt động không được làm server crash.

Một endpoint admin được bảo vệ hoặc trigger demo phía server có tài liệu rõ ràng là đủ; không cần giao diện quản trị đầy đủ. UDP là best-effort, không được tuyên bố bảo đảm nhận mọi thông báo.

### F05 — Chat qua WebSocket

- TUI vào phòng, gửi và hiển thị tin nhắn đến trong khi vẫn tương tác được.
- Server có Hub hoặc thiết kế tương đương để quản lý client đồng thời.
- Client phòng X không nhận tin nhắn phòng Y.
- Server kiểm tra membership của phòng.
- Dọn kết nối khi client ngắt; các client còn lại vẫn sử dụng được.

### F06 — Catalog Service qua gRPC

- `.proto` định nghĩa ít nhất ba unary RPC: `SearchManga`, `GetManga`, `UpdateChapters`.
- Generate Go client/server stubs thật và đưa vào source nộp.
- Catalog Service chạy riêng và lưu catalog trong SQLite.
- Gin sử dụng RPC cho tìm kiếm/chi tiết và release chương.
- Xử lý manga không tồn tại, cập nhật không hợp lệ và dịch vụ không khả dụng bằng gRPC status phù hợp.
- Client gRPC có deadline để tránh chờ vô hạn.
- Demo request thật từ TUI, ID sai và tắt catalog dẫn đến HTTP error có kiểm soát.

## 5. F07 — Redis là phần mở rộng tùy chọn

Nếu triển khai Redis:

- Cache kết quả `GET /api/manga/:id` với TTL được ghi rõ; đề khuyến nghị 30 giây.
- Dùng cache-aside: HIT đọc Redis; MISS gọi catalog rồi ghi cache.
- SQLite của catalog vẫn là nguồn dữ liệu chính thức.
- Xóa cache key liên quan sau khi `UpdateChapters` thành công.
- Trả header `X-Cache: HIT` hoặc `X-Cache: MISS`.
- Demo `MISS → HIT → release chương → MISS` với số chương mới.
- Giải thích ứng xử khi Redis không khả dụng.

**Redis không bắt buộc để đạt A/A+ và không tự động mang lại A+.** Nên hoàn thành chắc F01–F06 trước.

## 6. TUI và hợp đồng mạng

### Các màn hình tối thiểu

- Login/Register.
- Manga Browser và Manga Details, có thao tác Add to Library.
- My Library và Update Chapter.
- Discussion: chọn phòng, gửi/nhận tin nhắn.
- Notifications: hiển thị sự kiện UDP.
- Connection Status/Help.

Điều hướng bằng bàn phím/shortcut, có phản hồi rõ ràng. Goroutine nhận mạng phải đưa thay đổi giao diện qua event loop của TUI; không cập nhật widget không an toàn từ goroutine mạng.

### HTTP endpoints theo hợp đồng khuyến nghị của đề

| Method | Path | Mục đích |
| --- | --- | --- |
| POST | `/api/auth/register` | Đăng ký |
| POST | `/api/auth/login` | Đăng nhập, nhận JWT |
| GET | `/api/manga?q=...` | Tìm catalog qua gRPC |
| GET | `/api/manga/:id` | Chi tiết manga qua gRPC, tùy chọn Redis |
| GET | `/api/library` | Thư viện của user đã xác thực |
| POST | `/api/library` | Thêm manga vào thư viện |
| PUT | `/api/library/:mangaId/progress` | Lưu tiến độ và phát sự kiện TCP |
| POST | `/api/admin/manga/:id/release` | Release chương qua gRPC và phát thông báo UDP |
| GET | `/api/health` | Health check backend |
| GET | `/ws` | WebSocket upgrade có xác thực cho chat |

HTTP trả JSON và status phù hợp: `400` input sai, `401` chưa xác thực, `403` không có quyền, `404` manga không tồn tại, `409` đăng ký xung đột, `503` catalog không khả dụng. TUI phải gọi backend đang chạy, không dùng response giả hoặc dữ liệu mẫu nhúng thay cho request.

### Message và cấu hình

- TCP: một JSON object trên mỗi dòng, kết thúc bằng newline; message đầu xác thực session. Framing bằng newline là bắt buộc vì TCP là byte stream.
- UDP: một JSON object trên mỗi datagram; có subscribe/unsubscribe/notification.
- WebSocket: JSON có trường room, server kiểm soát membership.
- gRPC: theo `.proto` đã commit và có deadline cho lời gọi từ Gin.

Port localhost được đề xuất, có thể cấu hình: HTTP/WS `8080`, TCP `9090`, UDP `9091`, gRPC `9092`, Redis `6379`. Tránh hardcode địa chỉ rải rác trong code.

## 7. Dữ liệu tối thiểu

Catalog có ít nhất **30 manga khác nhau**, thuộc ít nhất **4 thể loại**, đủ các trường của F02.

Có thể import seed JSON vào SQLite lúc startup nếu catalog đang trống. External metadata API là tùy chọn; không bắt buộc scraping, recommendation, payment hoặc social network.

| Dữ liệu | Nơi quản lý | Trường tối thiểu |
| --- | --- | --- |
| `users` | SQLite của Gin backend | `id`, `username`, `password_hash`, `created_at` |
| `user_library` | SQLite của Gin backend | `user_id`, `manga_id`, `status`, `current_chapter`, `updated_at`, `version` |
| `manga` | SQLite của Catalog Service | `id`, `title`, `author`, `genres`, `status`, `total_chapters`, `description` |

- Dùng database constraint để ngăn trùng `(user_id, manga_id)`.
- `version` tăng dần phía server cho từng bản ghi tiến độ; cơ chế giải quyết conflict đầy đủ là tùy chọn.
- Xác định user từ thông tin đã xác thực, không tin user ID tự gửi từ client.
- Restart phải giữ lại dữ liệu ứng dụng.

## 8. Kiểm thử và demo

Chuẩn bị demo khoảng **12–15 phút**: khoảng 7 phút chạy hệ thống, 3 phút hỏi đáp và 2–5 phút thay đổi/debug nhỏ. Giảng viên có thể thay đổi thứ tự kiểm tra.

Luồng demo cần sẵn sàng:

1. Chạy riêng Catalog Service, backend và TUI; mở thêm TUI thứ hai.
2. Đăng nhập, tìm manga, thêm thư viện, cập nhật tiến độ.
3. Hai TUI cùng tài khoản: A cập nhật → B tự đổi; tài khoản khác không nhận sự kiện riêng tư.
4. Subscribe UDP, release chương và xem thông báo trong TUI.
5. Chat giữa các client; kiểm tra cách ly phòng và ngắt kết nối.
6. Tắt catalog, quan sát lỗi có giới hạn thời gian, sau đó bật lại.
7. Restart để chứng minh persistence và chạy ít nhất một ca input sai/lỗi thực tế.
8. Nếu có Redis, chứng minh MISS/HIT/invalidation và dữ liệu mới.

Mức test tối thiểu cần chuẩn bị:

- Một ca bình thường và một ca lỗi/biên cho mỗi giao thức bắt buộc.
- Một ca hai client đồng thời.
- Một ca restart/persistence.
- Một ca truy cập không được phép.

Automated Go tests được khuyến nghị, gồm `go test ./...` và `go test -race ./...` trên hệ thống hỗ trợ. Ghi rõ hạn chế môi trường nếu có. Kết quả trong báo cáo phải là kết quả đã quan sát thật.

Cả hai sinh viên phải tham gia giải thích và debug. Vắng demo không phép sẽ nhận điểm 0 project theo quy định trong đề.

## 9. Technical Report bắt buộc

Nộp `REPORT.pdf` bằng tiếng Anh, khoảng **4–5 trang nội dung chính**, không tính bìa, references và phụ lục ngắn.

| Phần | Nội dung bắt buộc | Dung lượng gợi ý |
| --- | --- | --- |
| System Architecture | Sơ đồ có TUI, Gin, TCP, UDP, WS, catalog gRPC, SQLite; process và quyền sở hữu dữ liệu; Redis nếu có | Khoảng 1 trang |
| Why These Technologies? | Với từng giao thức: Feature → Data flow → Why this technology → What can fail; nêu giới hạn hoặc lựa chọn thay thế có ý nghĩa | Khoảng 1 trang |
| Implementation & Verification | Hai luồng end-to-end bằng sequence/flow diagram; bảng test expected/actual cho ca thường, biên, lỗi và nhiều client | Khoảng 1–2 trang |
| Challenges, Reflection & Contributions | Một lỗi thật: triệu chứng → nguyên nhân → sửa → retest; hạn chế; đóng góp từng thành viên; ba lần dùng AI có ý nghĩa | Khoảng 1 trang |

Ít nhất một tương tác AI phải liên quan đến quyết định kiểm chứng/review, chẳng hạn gợi ý đã được test, sửa hoặc bác bỏ. Không cần nộp transcript dài.

Báo cáo phải khớp code, port và hệ thống thật. Không chỉ chép lại đề hoặc ghép ảnh terminal. Một báo cáo đẹp không thay thế được demo mạng chạy thật.

## 10. Hồ sơ nộp

Nộp một file **`GroupXX_MangaHub.zip`** qua Blackboard trước **23:59 ngày demo được thông báo**, trừ khi giảng viên công bố hạn khác.

Archive gồm:

- Source Go cho `cmd/tui`, `cmd/backend`, `cmd/catalog` hoặc cấu trúc tương đương.
- Go modules/dependency locks.
- `.proto` và generated stubs.
- Seed data, schema và tests.
- `REPORT.pdf`.
- `README.md`: hướng dẫn chạy ngắn, prerequisites, lệnh chạy từng process, ports, dịch vụ cần thiết, tài khoản demo và hạn chế.
- Cấu hình mẫu như `.env.example`, không chứa secrets.

Không nộp token/password thật hoặc generated database chứa dữ liệu cá nhân. README chính thức là hướng dẫn chạy; bản giải thích này là tài liệu tham khảo riêng.

## 11. Mức điểm và ưu tiên

Các mức sau là mốc đánh giá về bằng chứng, không phải công thức tự động tính điểm.

| Mục tiêu | Ưu tiên |
| --- | --- |
| B− / B | TUI, Gin, SQLite và một số luồng mạng chạy được; khai báo trung thực phần thiếu |
| B+ | Hoàn thành F01–F06, đủ 5 giao thức tích hợp trong TUI và persistence |
| A− | Nhiều client, isolation, validation, disconnect và service-unavailable hoạt động đúng |
| A | Test có hệ thống, bằng chứng debug thật, cả hai giải thích tốt quyết định và giới hạn |
| A+ | Độ sâu về faults/concurrency, thích nghi khi demo hoặc Redis được triển khai và kiểm chứng tốt |

Thay Go/Gin hoặc Go/tview bằng stack khác vi phạm ràng buộc cốt lõi. Có đủ 5 protocol dưới dạng demo riêng lẻ cũng chưa đủ B+. Redis không bắt buộc cho A/A+.

## 12. Checklist hoàn thành

- [ ] Go/Gin backend, Go/tview TUI và Catalog Service chạy riêng.
- [ ] F01: đăng ký/đăng nhập, hash password, JWT, cách ly user.
- [ ] F02: tìm kiếm và xem manga qua HTTP → gRPC.
- [ ] F03: thư viện, lưu tiến độ, đồng bộ TCP giữa các phiên cùng user.
- [ ] F04: subscribe/unsubscribe UDP và thông báo chương mới trong TUI.
- [ ] F05: WebSocket chat, cách ly phòng, dọn kết nối.
- [ ] F06: ba unary RPC tối thiểu, generated stubs, statuses và deadlines.
- [ ] SQLite giữ dữ liệu sau restart; catalog có ít nhất 30 manga và 4 thể loại.
- [ ] TUI tương tác được khi sự kiện mạng đến, cập nhật UI an toàn.
- [ ] Có test thường/lỗi cho từng protocol, concurrency, persistence, unauthorized access.
- [ ] REPORT.pdf đủ kiến trúc, giải thích giao thức, bằng chứng test, lỗi thật, đóng góp và AI record.
- [ ] README hướng dẫn chạy và cấu hình mẫu đầy đủ.
- [ ] Cả hai thành viên sẵn sàng demo, giải thích và debug nhỏ.
- [ ] Nếu làm Redis: có bằng chứng cache-aside, TTL, invalidation và fallback khi lỗi.

**Nguyên tắc cuối cùng:** một chức năng chỉ được tính khi chạy được trong hệ thống MangaHub kết nối thật và cả hai thành viên giải thích được hành vi mạng.
