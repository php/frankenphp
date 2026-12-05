---
title: "Extension worker của FrankenPHP: PHP thread pool chạy nền"
description: Sử dụng Extension Workers của FrankenPHP để chạy một PHP thread pool chuyên biệt từ Go extension cho hàng đợi (queue), bộ lập lịch (scheduler), trình lắng nghe sự kiện và giao thức tùy chỉnh.
---

# Extension worker

Extension Workers cho phép [FrankenPHP extension](https://frankenphp.dev/docs/extensions/) của bạn quản lý một thread pool PHP chuyên biệt để thực thi tác vụ nền, xử lý sự kiện bất đồng bộ hoặc triển khai các giao thức tùy chỉnh. Tính năng này rất hữu ích cho hệ thống hàng đợi (queue), trình lắng nghe sự kiện, bộ lập lịch (scheduler), v.v.

## Đăng ký worker

### Đăng ký tĩnh

Nếu bạn không cần để người dùng tự cấu hình worker (đường dẫn script cố định, số lượng thread cố định), bạn chỉ cần đăng ký worker ngay trong hàm `init()`.

```go
// Đăng ký tĩnh extension worker trong FrankenPHP
package myextension

import (
	"github.com/dunglas/frankenphp"
	"github.com/dunglas/frankenphp/caddy"
)

// Biến toàn cục để giao tiếp với worker pool
var worker frankenphp.Workers

func init() {
	// Đăng ký worker khi module được nạp.
	worker = caddy.RegisterWorkers(
		"my-internal-worker", // Tên duy nhất
		"worker.php",         // Đường dẫn script (tương đối theo nơi chạy hoặc tuyệt đối)
		2,                    // Số lượng thread cố định
		// Các Lifecycle Hook tùy chọn
		frankenphp.WithWorkerOnServerStartup(func() {
			// Logic khởi tạo toàn cục...
		}),
	)
}
```

### Trong một Caddy module (người dùng có thể cấu hình)

Nếu bạn dự định chia sẻ extension của mình (chẳng hạn một hệ thống queue hoặc trình lắng nghe sự kiện dùng chung), bạn nên bọc nó trong một Caddy module. Cách này cho phép người dùng cấu hình đường dẫn script và số lượng thread thông qua `Caddyfile`. Bạn cần triển khai interface `caddy.Provisioner` và phân tích cú pháp `Caddyfile` ([xem ví dụ Caddy module của frankenphp-queue](https://github.com/dunglas/frankenphp-queue/blob/main/caddy.go)).

### Trong ứng dụng Go thuần (nhúng thư viện)

Nếu bạn đang [nhúng FrankenPHP vào một ứng dụng Go tiêu chuẩn không dùng Caddy](https://pkg.go.dev/github.com/dunglas/frankenphp#example-ServeHTTP), bạn có thể đăng ký extension worker bằng `frankenphp.WithExtensionWorkers` khi khởi tạo các tùy chọn.

## Tương tác với worker

Khi worker pool đã hoạt động, bạn có thể đẩy tác vụ sang cho nó xử lý. Việc này có thể thực hiện ngay trong [các hàm gốc xuất sang PHP](https://frankenphp.dev/docs/extensions/#writing-the-extension), hoặc từ bất kỳ logic Go nào như bộ lập lịch cron, trình lắng nghe sự kiện (MQTT, Kafka) hay bất kỳ goroutine nào khác.

### Chế độ không giao diện HTTP (Headless): `SendMessage`

Dùng `SendMessage` để truyền trực tiếp dữ liệu thô tới script worker của bạn. Cách này lý tưởng cho hệ thống hàng đợi hoặc các lệnh đơn giản.

#### Ví dụ extension hàng đợi bất đồng bộ

```go
// FrankenPHP extension: đẩy thông điệp thô tới worker qua SendMessage
// #include <Zend/zend_types.h>
import "C"
import (
	"context"
	"unsafe"
	"github.com/dunglas/frankenphp"
)

//export_php:function my_queue_push(mixed $data): bool
func my_queue_push(data *C.zval) bool {
	// 1. Đảm bảo worker đã sẵn sàng
	if worker == nil {
		return false
	}

	// 2. Đẩy tác vụ tới worker chạy nền
	_, err := worker.SendMessage(
		context.Background(), // Go context tiêu chuẩn
		unsafe.Pointer(data), // Dữ liệu truyền cho worker
		nil, // http.ResponseWriter tùy chọn
	)

	return err == nil
}
```

Một `zval` thuộc về PHP thread đã tạo ra nó, do đó `SendMessage` chuyển đổi nó bằng `GoValue()` và worker sẽ nhận một bản giá trị riêng của mình.
Giá trị gốc vẫn thuộc quyền sở hữu của bên gọi. Các mảng danh sách (list) được đánh lại chỉ số, còn các mảng khác dùng khóa dạng chuỗi.
Các kiểu không thể chuyển đổi, chẳng hạn đối tượng (object), sẽ khiến `SendMessage` trả về lỗi.

### Giả lập HTTP: `SendRequest`

Dùng `SendRequest` nếu extension của bạn cần gọi một script PHP vốn kỳ vọng môi trường web tiêu chuẩn (được nạp sẵn `$_SERVER`, `$_GET`, v.v.).

```go
// FrankenPHP extension: gọi script worker PHP qua SendRequest (giả lập HTTP)
// #include <Zend/zend_types.h>
import "C"
import (
	"net/http"
	"net/http/httptest"
	"unsafe"
	"github.com/dunglas/frankenphp"
)

//export_php:function my_worker_http_request(string $path): string
func my_worker_http_request(path *C.zend_string) unsafe.Pointer {
	// 1. Chuẩn bị request và bộ ghi nhận response
	url := frankenphp.GoString(unsafe.Pointer(path))
	req, _ := http.NewRequest("GET", url, http.NoBody)
	rr := httptest.NewRecorder()

	// 2. Đẩy request tới worker
	if err := worker.SendRequest(rr, req); err != nil {
		return nil
	}

	// 3. Trả về nội dung response đã ghi nhận
	return frankenphp.PHPString(rr.Body.String(), false)
}
```

## Script worker

Script worker PHP chạy trong một vòng lặp và có thể xử lý cả thông điệp thô lẫn HTTP request.

```php
<?php
// Script extension worker FrankenPHP: xử lý thông điệp thô và HTTP request
$handler = function ($payload = null) {
    // Trường hợp 1: Chế độ thông điệp (Message Mode)
    if ($payload !== null) {
        return "Received payload: " . $payload;
    }

    // Trường hợp 2: Chế độ HTTP (các biến siêu toàn cục chuẩn của PHP đã được nạp)
    echo "Hello from page: " . $_SERVER['REQUEST_URI'];
};

while (frankenphp_handle_request($handler)) {
    gc_collect_cycles();
}
```

## Các hook vòng đời (Lifecycle hooks)

FrankenPHP cung cấp các hook để thực thi mã Go tại những thời điểm cụ thể trong vòng đời của worker.

| Loại hook  | Tên tùy chọn                 | Chữ ký               | Ngữ cảnh & trường hợp sử dụng                                                    |
| :--------- | :--------------------------- | :------------------- | :------------------------------------------------------------------------------- |
| **Server** | `WithWorkerOnServerStartup`  | `func()`             | Khởi tạo toàn cục. Chạy **một lần**. Ví dụ: Kết nối NATS/Redis.                  |
| **Server** | `WithWorkerOnServerShutdown` | `func()`             | Dọn dẹp toàn cục. Chạy **một lần**. Ví dụ: Đóng các kết nối dùng chung.          |
| **Thread** | `WithWorkerOnReady`          | `func(threadID int)` | Khởi tạo theo thread. Được gọi khi thread khởi động. Nhận vào Thread ID.         |
| **Thread** | `WithWorkerOnShutdown`       | `func(threadID int)` | Dọn dẹp theo thread. Nhận vào Thread ID.                                         |

### Ví dụ

```go
// FrankenPHP extension worker sử dụng các lifecycle hook
package myextension

import (
    "fmt"
    "github.com/dunglas/frankenphp"
    frankenphpCaddy "github.com/dunglas/frankenphp/caddy"
)

func init() {
    workerHandle = frankenphpCaddy.RegisterWorkers(
        "my-worker", "worker.php", 2,

        // Khởi động máy chủ (Toàn cục)
        frankenphp.WithWorkerOnServerStartup(func() {
            fmt.Println("Extension: Server starting up...")
        }),

        // Thread sẵn sàng (Theo từng thread)
        // Lưu ý: Hàm nhận một số nguyên biểu thị Thread ID
        frankenphp.WithWorkerOnReady(func(id int) {
            fmt.Printf("Extension: Worker thread #%d is ready.\n", id)
        }),
    )
}
```
