---
title: "Mô hình bảo mật FrankenPHP: ranh giới tin cậy giữa Go và PHP"
description: "Xác định ranh giới tin cậy của FrankenPHP: đầu vào nào không đáng tin cậy, runtime Go/C chịu trách nhiệm gì, và phần nào thuộc về ứng dụng PHP hoặc các dự án upstream."
---

# Mô hình bảo mật

Tài liệu này mô tả mô hình tin cậy (trust model) của FrankenPHP: đầu vào nào được tin cậy, đầu vào nào không, và ranh giới giữa chúng nằm ở đâu.
Mục đích là hỗ trợ các đợt kiểm tra bảo mật (security audit) và công cụ quét tự động đánh giá chính xác **bản thân FrankenPHP**, chứ không phải các ứng dụng PHP mà nó phục vụ.

Về các cơ chế nội bộ được nhắc tới tại đây (thread, ranh giới CGO, cô lập môi trường), hãy xem [Cấu trúc bên trong](internals.md).
Về sự tồn tại của trạng thái trong các tiến trình chạy dài hạn, hãy xem [Chế độ worker](worker.md).

## Ranh giới tin cậy

FrankenPHP vận hành trong một ngăn xếp gồm bốn tác nhân tách biệt:

| Tác nhân                 | Mức độ tin cậy                 | Ghi chú                                                                                                                                                                     |
| ------------------------ | ------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Client từ xa**         | Không tin cậy                  | HTTP request (phương thức, URI, header, cookie, body, tệp tải lên) là nguồn dữ liệu đầu vào không an toàn (tainted input) chính.                                             |
| **Người vận hành**       | Tin cậy                        | Cung cấp cấu hình triển khai: `Caddyfile`, biến môi trường, `php.ini`, các PHP extension và Caddy module được cài đặt, cùng chính mã nguồn ứng dụng.                        |
| **Mã nguồn ứng dụng PHP** | Tin cậy *theo nguồn gốc*       | Do người vận hành triển khai, nên FrankenPHP không bao giờ thực thi mã do kẻ tấn công gửi lên, nhưng mã này lại *tiêu thụ* dữ liệu request không đáng tin cậy.              |
| **FrankenPHP (Go + C)**  | Cơ sở tính toán tin cậy (TCB)  | Nhúng PHP, truyền dữ liệu vào/ra và cô lập request cùng thread. Các khiếm khuyết của chính thành phần này là phạm vi mà tài liệu này đề cập.                                |

## Nguồn gốc mã nguồn so với độ tin cậy dữ liệu

Đây là sự phân biệt quan trọng nhất, giúp giải quyết phần lớn sự nhầm lẫn kiểu "chúng ta có tin cậy PHP hay không?":

- **Nguồn gốc mã nguồn được tin cậy.** FrankenPHP chỉ thực thi các tệp PHP do người vận hành triển khai: script được phân giải dưới document root, hoặc script worker được cấu hình. Nó không bao giờ thực thi mã nằm trong chính request (body, query string, header): ranh giới SAPI chỉ truyền *dữ liệu*, không bao giờ truyền *mã* không đáng tin cậy.
- **Dữ liệu request là không an toàn (tainted).** Mọi thứ mà mã PHP đọc từ request (`$_GET`, `$_POST`, `$_COOKIE`, `$_FILES`, `$_SERVER`, `php://input`) đều không đáng tin cậy, giống hệt mọi PHP SAPI khác. Làm sạch và kiểm tra dữ liệu là trách nhiệm của ứng dụng.

Do đó, câu "chúng ta tin cậy những gì đến từ PHP" là đúng đối với *mã nguồn*, còn "SAPI truyền dữ liệu không đáng tin cậy" là đúng đối với *dữ liệu*: hai nhận định này không mâu thuẫn nhau.
Nhiệm vụ của FrankenPHP là truyền tải trung thực dữ liệu không an toàn đó và ngăn không cho dữ liệu của request này rò rỉ sang request khác.

## Trách nhiệm của FrankenPHP

Cơ sở tính toán tin cậy (trusted computing base) có ba nhiệm vụ. Các lỗ hổng bảo mật của FrankenPHP đều nằm trong một trong ba phạm vi sau:

1. **Truyền tải trung thực**: ánh xạ request vào các biến siêu toàn cục của PHP cùng `php://input`, và chuyển đầu ra cùng header của PHP trả về client mà không tạo ra lỗ hổng chèn mã/header (header/CRLF injection, request smuggling, thực thi nhầm tệp).
2. **Cô lập (Isolation)**: ngăn trạng thái có phạm vi theo request vượt ranh giới giữa các request, giữa các PHP thread và giữa các vòng lặp worker.
3. **An toàn bộ nhớ**: quản lý ranh giới CGO (Go ↔ C/PHP) mà không làm hỏng bộ nhớ.

## Trong phạm vi: bề mặt tấn công của riêng FrankenPHP

Đây là các bề mặt do FrankenPHP quản lý. Một lỗ hổng tại đây chính là lỗ hổng của FrankenPHP:

- **Ánh xạ request sang biến siêu toàn cục** (`cgi.go`, `frankenphp_register_server_vars`): dựng `$_SERVER`, `REMOTE_ADDR`, `SCRIPT_NAME`, `PATH_INFO` và các biến CGI khác từ request.
- **Phân giải đường dẫn script PHP**: đường dẫn request được tách theo `split_path` (mặc định `.php`) thành `SCRIPT_NAME` / `PATH_INFO`, sau đó ghép với document root bằng `sanitizedPathJoin` (`filepath.Join(root, filepath.Clean("/"+reqPath))`), giúp ngăn `SCRIPT_FILENAME` thoát khỏi document root (lỗ hổng path traversal). Chỉ thị `php_server` còn thiết lập thêm quy tắc viết lại `try_files` mặc định định tuyến request đến tệp tồn tại hoặc front controller, giảm thiểu rủi ro thực thi nhầm tệp kinh điển của PHP-FPM.
- **Cô lập trạng thái trong chế độ worker**: FrankenPHP đặt lại `$_GET`, `$_POST`, `$_COOKIE`, `$_FILES`, `$_SERVER` và `$_REQUEST` giữa các request, xóa tường minh `$_SESSION` (vốn có thể rò rỉ giữa các request) cũng như các biến thêm bằng `output_add_rewrite_var()`, và giải phóng các đối tượng một request để lại trong biến siêu toàn cục trước khi request kế tiếp bắt đầu; tuy nhiên **`$_ENV` không được đặt lại**, và các giá trị ghi bằng `putenv()`, các callback `register_shutdown_function()` (chạy khi script worker dừng, trong chính request làm dừng nó), trạng thái lỗi gần nhất của PHP và extension (`error_get_last()`, `libxml_get_errors()`, ...), trạng thái của các hàm khác không gắn với request (`strtok()`, `http_get_last_response_headers()`, ...), biến `static`, thuộc tính tĩnh của lớp, biến toàn cục và các thiết lập runtime của engine (`ini_set()`, stream context mặc định, múi giờ mặc định, thư mục làm việc, ...) vẫn tồn tại xuyên suốt các request trên cùng một thread. Dữ liệu riêng theo request hoặc người dùng bị bỏ sót trong các trạng thái đó có thể rò rỉ sang request sau (xem [Chế độ worker](worker.md#trạng-thái-tồn-tại-giữa-các-request)).
- **Cô lập môi trường theo từng thread**: `frankenphp_putenv()` / `frankenphp_getenv()` thao tác trên một `sandboxed_env` cục bộ của thread. Các lệnh ghi `putenv()` nằm gọn trong sandbox này và không bao giờ chạm tới biến môi trường OS toàn cục của tiến trình, nhờ vậy một giá trị bí mật được thiết lập bởi một request không thể rò rỉ sang các tiến trình con (`proc_open`, `exec`, ...), sang phía Go/Caddy hay sang các thread khác. Trong chế độ worker, giá trị đó vẫn hiển thị với các request tiếp theo trên cùng thread cho đến khi script worker khởi động lại. Một tiến trình con cần đọc biến đó phải được truyền tường minh thông qua tham số môi trường của `proc_open()` (xem [Cấu trúc bên trong](internals.md#cô-lập-môi-trường-theo-từng-thread)).
- **Ranh giới bộ nhớ CGO**: cơ chế ghim chuỗi Go (string pinning) và vòng đời `C.CString()` / `free()` xuyên qua ranh giới Go ↔ C.
- **Caddy admin API**: các endpoint `/frankenphp/workers/restart` và `/frankenphp/threads` được cung cấp thông qua admin API của Caddy (mặc định lắng nghe trên `localhost:2019`). Việc mở endpoint này ra ngoài localhost là quyết định của người vận hành.
- **Xử lý proxy tin cậy (Trusted proxy)**: các header `X-Forwarded-*` đến luôn đi tới PHP dưới dạng các giá trị `$_SERVER['HTTP_X_FORWARDED_*']` không an toàn; chúng chỉ được tin cậy để suy ra IP client và giao thức thực khi [`trusted_proxies`](production.md#chạy-phía-sau-reverse-proxy) được cấu hình.
- **Request body gửi chậm**: một client khai báo có body rồi gửi nhỏ giọt hoặc treo kết nối sẽ giữ chặt thread xử lý trong suốt thời gian đó. Với một thread pool hữu hạn, đủ nhiều kết nối như vậy sẽ làm cạn kiệt pool (tấn công DoS kiểu slow-POST). FrankenPHP áp dụng thời gian chờ nhàn rỗi mặc định 60 giây khi đọc body ([`request_body_timeout`](config.md#cấu-hình-caddyfile)), đặt lại mốc thời hạn trước mỗi lần đọc để các lượt tải lên ổn định với mọi kích thước vẫn thành công trong khi kết nối bị treo sẽ bị ngắt với response `408 Request Timeout` và thread được giải phóng. Script tự đọc body thông qua `php://input` hoặc `request_parse_body()` sẽ nhận ngoại lệ `FrankenPHP\RequestBodyIncompleteException` thay vì một body bị cắt cụt.

## Ngoài phạm vi

- **Các lỗ hổng trong mã PHP của ứng dụng** (SQL injection, XSS, giải tuần tự không an toàn, v.v.). FrankenPHP chuyển dữ liệu request không đáng tin cậy tới ứng dụng nguyên vẹn; phòng chống các lỗi này là trách nhiệm của ứng dụng, giống như với mọi SAPI khác.
- **Các khiếm khuyết trong thành phần upstream** mà FrankenPHP sử dụng (PHP, Caddy, Go) hoặc trong các dự án xây dựng phía trên nó (Laravel Octane, Symfony Runtime). Hãy báo cáo chúng cho dự án tương ứng.

## Báo cáo lỗ hổng bảo mật

Xem [`SECURITY.md`](../../SECURITY.md) để biết cách báo cáo sự cố bảo mật ảnh hưởng đến FrankenPHP.
