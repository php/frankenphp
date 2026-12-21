---
title: "Chế độ cổ điển của FrankenPHP: thay thế trực tiếp PHP-FPM"
description: Chạy FrankenPHP ở chế độ cổ điển để thay thế trực tiếp cho PHP-FPM hoặc Apache mod_php, với thread pool cố định hoặc tự động mở rộng phục vụ trực tiếp các tệp PHP.
---

# Sử dụng chế độ cổ điển

Nếu không có cấu hình bổ sung nào, FrankenPHP sẽ hoạt động ở chế độ cổ điển (classic mode). Ở chế độ này, FrankenPHP vận hành giống như một máy chủ PHP truyền thống, trực tiếp phục vụ các tệp PHP. Nhờ vậy, nó có thể thay thế trực tiếp cho PHP-FPM hoặc Apache với mod_php một cách liền mạch.

Tương tự Caddy, FrankenPHP tiếp nhận số lượng kết nối không giới hạn và sử dụng [số lượng thread cố định](config.md#cấu-hình-caddyfile) để xử lý chúng. Số kết nối được tiếp nhận và đưa vào hàng đợi chỉ bị giới hạn bởi tài nguyên hệ thống khả dụng.
Thread pool PHP vận hành với số lượng thread cố định được khởi tạo ngay khi khởi động, tương tự chế độ static của PHP-FPM. Bạn cũng có thể cho phép các thread [tự động mở rộng khi chạy](performance.md#max_threads), tương tự chế độ dynamic của PHP-FPM.

Các kết nối trong hàng đợi sẽ chờ vô thời hạn cho đến khi có một PHP thread rảnh để xử lý. Để tránh tình trạng này, bạn có thể dùng tùy chọn `max_wait_time` trong [cấu hình toàn cục của FrankenPHP](config.md#cấu-hình-caddyfile) nhằm giới hạn khoảng thời gian một request được phép chờ thread PHP rảnh trước khi bị từ chối.
Ngoài ra, bạn nên thiết lập [thời gian chờ ghi (write timeout) hợp lý trong Caddy](https://caddyserver.com/docs/caddyfile/options#timeouts).

Mỗi tiến trình Caddy chỉ khởi tạo một thread pool FrankenPHP duy nhất và dùng chung cho tất cả các khối `php_server`.
