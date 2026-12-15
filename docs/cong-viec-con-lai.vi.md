# MangaHub — Các yêu cầu còn lại

Đối chiếu với [đề bài phiên bản 3.0](../IT096IIU_MangaHub_Project_Student.pdf). Bộ dữ liệu ban đầu có 182 manga riêng biệt thuộc 32 thể loại.

## Chức năng (đã xong)

- [x] **Giao diện terminal (F01–F05).** TUI bằng `tview` ở [frontend/tui](../frontend/tui), chạy bằng `go run ./cmd/tui`. Có đủ: đăng ký, đăng nhập, tìm và mở manga, thêm vào thư viện, cập nhật chương và status, chat theo phòng, nhận thông báo UDP, xem trạng thái kết nối và trợ giúp. Mọi thao tác mạng chạy trong goroutine và cập nhật màn hình qua `QueueUpdateDraw`. Test: [tests/e2e/tui_test.go](../tests/e2e/tui_test.go).
- [x] **Quyền sở hữu dữ liệu (F01, F03).** Backend Gin (`cmd/backend`) giữ users, user_library và reading_history trong `mangahub.db`. Catalog Service (`cmd/catalog`) chỉ giữ manga trong `catalog.db`. Test TC-FAIL-07…10 kiểm tra cả hai sau khi khởi động lại.
- [x] **Quy tắc cập nhật tiến độ (F03).** Mỗi mục có `version`, server tăng sau mỗi lần lưu. Kiểm tra `0 <= current_chapter <= total_chapters`, kể cả khi tổng bằng 0 ([backend/core/validation.go](../backend/core/validation.go)).
- [x] **Đồng bộ TCP giữa các phiên (F03).** Chỉ gửi `progress_updated` sau khi ghi SQLite thành công, và chỉ đến các phiên *khác* của cùng tài khoản. Phiên gửi nhận `progress_saved` (TC-TCP-08, TC-TCP-14).
- [x] **Hợp đồng gRPC và dữ liệu ban đầu (F02, F04, F06).** `MangaService` có `SearchManga`, `GetManga`, `RelatedManga`, `UpdateChapters`. Release của admin gọi `UpdateChapters`. Mọi lời gọi có deadline (`MANGAHUB_CATALOG_TIMEOUT`, 3 giây). Seed chỉ nạp khi catalog trống.
- [x] **Đóng gói chạy.** Có `.env.example`; Docker Compose gồm 2 service (`catalog`, `backend`); README là hướng dẫn chạy ngắn.

## Demo và nộp bài (nhóm tự làm)

- [ ] **Tập demo theo [live-demo-script.vi.md](live-demo-script.vi.md)** ít nhất 2 lần và bấm giờ. Thử bước UDP với Docker Compose trên máy demo. Nếu thông báo không tới thì chạy bằng `go run`.
- [ ] **Viết báo cáo `REPORT.pdf`** bằng tiếng Anh, khoảng 4–5 trang nội dung chính: kiến trúc, lý do chọn từng giao thức, hai luồng đầu cuối, bằng chứng kiểm thử, một lỗi thực tế từ triệu chứng đến kiểm thử lại, giới hạn, đóng góp từng thành viên. Phần AI mở đầu bằng bảng `AI tool | part or file | what the AI did | what you checked or changed | member`, rồi mô tả 3 lần dùng AI có ý nghĩa.
- [ ] **Slides `T<team>-slides.pdf`** (4 slide) và nộp cùng link GitHub trước 23:59 thứ Bảy 19/12/2026.

Redis (F07) là phần mở rộng tùy chọn.
