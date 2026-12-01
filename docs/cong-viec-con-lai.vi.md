# MangaHub — Các yêu cầu còn lại

Dự án đã có kết nối HTTP, TCP, UDP, WebSocket và gRPC chạy thật. Bộ dữ liệu ban đầu có 182 manga riêng biệt thuộc 32 thể loại. Nhóm có thể dùng danh sách dưới đây để theo dõi phần còn thiếu khi đối chiếu với [đề bài phiên bản 3.0](../IT096IIU_MangaHub_Project_Student.pdf).

## Chức năng cần hoàn thiện

- [ ] **Giao diện terminal (F01–F05, trang 1–4).** Xây dựng TUI bằng Go và `tview`, hỗ trợ điều khiển bằng bàn phím. Người dùng cần đăng ký, đăng nhập, tìm và chọn manga, xem chi tiết, quản lý thư viện, cập nhật chương, chat theo phòng, nhận thông báo và xem trạng thái kết nối hoặc trợ giúp. Khi nhận dữ liệu mạng, chuyển thao tác cập nhật màn hình qua vòng lặp sự kiện của TUI để người dùng vẫn gõ và điều hướng được.
- [ ] **Quyền sở hữu dữ liệu (F01, F03, trang 3–5).** Hiện gRPC core lưu cả tài khoản, thư viện và manga. Chuyển việc đọc và ghi tài khoản, thư viện và tiến độ sang SQLite của Gin backend. Catalog Service quản lý SQLite chứa manga. Kiểm tra dữ liệu của cả hai bên sau khi khởi động lại.
- [ ] **Quy tắc cập nhật tiến độ (F03, trang 3–5).** Lưu trường `version` cho từng mục trong thư viện và tăng giá trị này trên server sau mỗi lần cập nhật thành công. Kiểm tra `0 <= current_chapter <= total_chapters`, kể cả khi tổng số chương bằng 0. [Quy tắc hiện tại](../backend/grpcserver/library/validation.go)
- [ ] **Đồng bộ TCP giữa các phiên (F03, trang 3).** Sau khi ghi SQLite thành công, chỉ gửi sự kiện đến các phiên *khác* của cùng tài khoản. Sửa ca kiểm thử TC-TCP-08 đang mong đợi cả phiên gửi nhận lại sự kiện. Dùng cùng tài khoản ở phiên A và B, tài khoản khác ở phiên C. Khi A cập nhật chương, B phải tự đổi số chương trên màn hình và C không nhận sự kiện. [Bài kiểm thử TCP](../tests/e2e/tcp_test.go)
- [ ] **Hợp đồng gRPC và dữ liệu ban đầu (F02, F04, F06, trang 3–4).** Hiện catalog cung cấp `SearchManga`, `GetManga` và `ReleaseChapter`. Bổ sung unary RPC `UpdateChapters` theo đề, sinh lại mã Go cho client và server, rồi cho Gin gọi RPC khi quản trị viên phát hành chương. Chỉ nạp dữ liệu ban đầu khi catalog còn trống. [Hợp đồng gRPC](../proto/manga.proto) · [Mã khởi tạo catalog](../backend/grpcserver/bootstrap.go)

## Demo và nộp bài

- [ ] **Chạy demo từ TUI (trang 6–7).** Ghi rõ cách khởi động riêng Catalog Service, Gin backend và TUI. Kiểm tra hai TUI đã đăng ký nhận được thông báo UDP khi có chương mới và phiên chưa đăng ký không nhận. Với WebSocket, kiểm tra cách ly phòng và cho một người thoát trong lúc những người còn lại tiếp tục chat. Dừng catalog khi đang tìm manga để xác nhận TUI hiển thị lỗi trong thời hạn đã cấu hình. Ghi kết quả mong đợi và kết quả quan sát được.
- [ ] **Viết báo cáo (trang 6–8).** Chuẩn bị `REPORT.pdf` bằng tiếng Anh với khoảng 4–5 trang nội dung chính. Trình bày kiến trúc, lý do chọn từng giao thức, hai luồng xử lý đầu cuối, bằng chứng kiểm thử, một lỗi thực tế từ triệu chứng đến kiểm thử lại, giới hạn và đóng góp từng thành viên. Ghi ba lần sử dụng AI có ý nghĩa, trong đó có ít nhất một quyết định dựa trên việc kiểm chứng hoặc rà soát gợi ý.
- [ ] **Đóng gói bài nộp (trang 8).** Thêm cấu hình mẫu như `.env.example` với giá trị minh họa. Đóng gói mã nguồn Go, tệp module, hợp đồng protobuf và mã đã sinh, dữ liệu mẫu, schema, bài kiểm thử, hướng dẫn chạy và báo cáo thành `GroupXX_MangaHub.zip`.

Redis (F07) là phần mở rộng tùy chọn.
