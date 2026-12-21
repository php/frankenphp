---
title: Ghi log trong FrankenPHP với frankenphp_log() và Caddy
description: Xuất log có cấu trúc từ PHP bằng frankenphp_log() hoặc error_log() trong FrankenPHP, được định tuyến qua hệ thống ghi log của Caddy dưới dạng JSON cho Datadog, Loki hoặc Elastic.
---

# Ghi log

> [!TIP]
> Ghi log là một phần trong hệ sinh thái khả năng quan sát (observability) của FrankenPHP. Xem trang [Khả năng quan sát (Observability)](observability.md) để có bức tranh tổng thể, bao gồm giám sát thời gian thực và metrics.

FrankenPHP tích hợp liền mạch với [hệ thống ghi log của Caddy](https://caddyserver.com/docs/logging).
Bạn có thể ghi log bằng các hàm PHP tiêu chuẩn hoặc tận dụng hàm chuyên dụng `frankenphp_log()` để có khả năng
ghi log có cấu trúc nâng cao.

## `frankenphp_log()`

Hàm `frankenphp_log()` cho phép bạn xuất log có cấu trúc trực tiếp từ ứng dụng PHP,
giúp việc thu thập dữ liệu vào các nền tảng như Datadog, Grafana Loki hay Elastic cũng như hỗ trợ OpenTelemetry trở nên thuận tiện hơn nhiều.

Bên dưới, `frankenphp_log()` bọc [gói `log/slog` của Go](https://pkg.go.dev/log/slog) để cung cấp các tính năng ghi log
phong phú.

Các bản ghi log này bao gồm mức độ nghiêm trọng (severity level) và dữ liệu ngữ cảnh tùy chọn.

```php
function frankenphp_log(string $message, int $level = FRANKENPHP_LOG_LEVEL_INFO, array $context = []): void
```

### Tham số

- **`message`**: Chuỗi thông điệp log.
- **`level`**: Mức độ nghiêm trọng của log. Có thể là bất kỳ số nguyên nào. Các hằng số tiện lợi được cung cấp sẵn cho các mức phổ biến: `FRANKENPHP_LOG_LEVEL_DEBUG` (`-4`), `FRANKENPHP_LOG_LEVEL_INFO` (`0`), `FRANKENPHP_LOG_LEVEL_WARN` (`4`) và `FRANKENPHP_LOG_LEVEL_ERROR` (`8`). Mặc định là `FRANKENPHP_LOG_LEVEL_INFO`.
- **`context`**: Một mảng kết hợp (associative array) chứa dữ liệu bổ sung đi kèm bản ghi log.

### Ví dụ

```php
<?php

// Ghi một thông điệp thông tin đơn giản
frankenphp_log("Hello from FrankenPHP!");

// Ghi một cảnh báo kèm dữ liệu ngữ cảnh
frankenphp_log(
    "Memory usage high",
    FRANKENPHP_LOG_LEVEL_WARN,
    [
        'current_usage' => memory_get_usage(),
        'peak_usage' => memory_get_peak_usage(),
    ],
);

```

Khi xem log (ví dụ qua `docker compose logs`), đầu ra sẽ hiển thị dưới dạng JSON có cấu trúc:

```json
{"level":"info","ts":1704067200,"logger":"frankenphp","msg":"Hello from FrankenPHP!"}
{"level":"warn","ts":1704067200,"logger":"frankenphp","msg":"Memory usage high","current_usage":10485760,"peak_usage":12582912}
```

`frankenphp_log()` cũng khả dụng trong `frankenphp php-cli`, nơi hàm ghi ra luồng lỗi chuẩn (standard error).
`php-cli` không nạp `Caddyfile`, nên các chỉ thị `log` trong `Caddyfile` không áp dụng tại đây.

## `error_log()`

FrankenPHP cũng hỗ trợ ghi log bằng hàm `error_log()` chuẩn của PHP. Nếu tham số `$message_type` có giá trị là `4` (SAPI),
các thông điệp này sẽ được chuyển tiếp tới logger của Caddy.

Mặc định, thông điệp gửi qua `error_log()` được xử lý như văn bản không có cấu trúc.
Cách này hữu ích để tương thích với các ứng dụng hoặc thư viện sẵn có vốn phụ thuộc vào thư viện chuẩn PHP.

### Ví dụ với error_log()

```php
error_log("Database connection failed", 4);
```

Thông điệp này sẽ xuất hiện trong log của Caddy, thường có tiền tố cho biết nó bắt nguồn từ PHP.

> [!TIP]
> Để tăng khả năng quan sát trong môi trường production, hãy ưu tiên `frankenphp_log()`
> vì nó cho phép lọc log theo mức độ (Debug, Error, v.v.)
> và truy vấn theo từng trường cụ thể trong hạ tầng quản lý log của bạn.
