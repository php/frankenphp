---
title: Sử dụng FrankenPHP như một thư viện Go
description: Nhúng PHP vào bất kỳ chương trình Go nào bằng thư viện FrankenPHP, phục vụ script PHP qua net/http và giới hạn phạm vi worker theo từng thực thể máy chủ.
---

# Sử dụng FrankenPHP như một thư viện Go

FrankenPHP không chỉ là một Caddy module: nó có thể được nhúng dưới dạng thư viện vào bất kỳ chương trình Go nào để thực thi các script PHP thông qua `net/http`.

Các yêu cầu biên dịch tương tự như khi [biên dịch FrankenPHP từ mã nguồn](compile.md): một bản PHP được build với embed SAPI và bật ZTS, cùng các cờ CGO tương ứng.

## Bắt đầu nhanh

Tạo một `Server`, đăng ký nó khi khởi tạo FrankenPHP và sử dụng nó như một `http.Handler`.

Để xem ví dụ tối giản, hãy tham khảo [https://pkg.go.dev](https://pkg.go.dev/github.com/dunglas/frankenphp#example-ServeHTTP)

`NewServer()` nhận đường dẫn thư mục gốc (document root), theo sau là các tùy chọn:

- `WithServerName()`: tên dễ đọc dùng để gắn nhãn worker, metrics và log cho máy chủ (mặc định là `server_<idx>` lúc đăng ký)
- `WithServerSplitPath()`: các hậu tố tách đường dẫn (mặc định là `[".php"]`)
- `WithServerEnv()`: các biến môi trường cung cấp cho mọi request
- `WithServerLogger()`: `*slog.Logger` sẽ dùng (mặc định dùng logger toàn cục)

`Init()` khởi chạy PHP runtime và bắt buộc chỉ được gọi đúng một lần trước khi phục vụ request; `Shutdown()` dừng runtime. `Validate()` nhận cùng các tùy chọn và kiểm tra xem `Init()` có chấp nhận chúng hay không mà không khởi chạy gì: một tiến trình chủ muốn thay thế cấu hình đang chạy nên gọi hàm này trước khi dừng cấu hình hiện tại, vì `Init()` chỉ báo lỗi khai báo sau khi runtime cũ đã dừng. Gọi `Server.ServeHTTP()` trước `Init()` hoặc sau `Shutdown()` sẽ trả về lỗi `ErrNotRunning`. Cùng một `*Server` có thể được truyền lại cho `Init()` sau khi gọi `Shutdown()`, chẳng hạn để nạp lại cấu hình.

## Nhiều máy chủ (Multiple servers)

Bạn có thể đăng ký nhiều máy chủ cùng lúc, mỗi máy chủ có thư mục gốc, biến môi trường và logger riêng. Cách này tương ứng với việc khai báo nhiều khối `php_server` trong một `Caddyfile`:

```go
// Đăng ký hai máy chủ với thư mục gốc tách biệt
api, _ := frankenphp.NewServer("api/public/")
admin, _ := frankenphp.NewServer("admin/public/")

err := frankenphp.Init(
	frankenphp.WithServer(api),
	frankenphp.WithServer(admin),
)
```

Các request được phục vụ qua `api.ServeHTTP()` chỉ nhìn thấy cấu hình (và như trình bày bên dưới, cả các worker) của riêng máy chủ đó.

## Worker

Các [script worker](worker.md) được khai báo bằng `WithWorkers()`. Bạn có thể giới hạn phạm vi một worker cho một máy chủ cụ thể bằng `WithWorkerServerScope()`: khi đó chỉ các request do thực thể máy chủ đó xử lý mới đi tới worker này. Request được khớp theo đường dẫn script hoặc theo một matcher tùy chỉnh đăng ký qua `WithWorkerMatcher()`:

```go
// Giới hạn phạm vi worker cho một máy chủ
server, _ := frankenphp.NewServer("public/")

err := frankenphp.Init(
	frankenphp.WithServer(server),
	frankenphp.WithWorkers("app", "public/index.php", 4,
		frankenphp.WithWorkerServerScope(server),
	),
	frankenphp.WithWorkers("api", "public/api.php", 2,
		frankenphp.WithWorkerServerScope(server),
		frankenphp.WithWorkerMatcher(func(r *http.Request) bool {
			return strings.HasPrefix(r.URL.Path, "/api/")
		}),
	),
)
```

Các worker khai báo không có phạm vi máy chủ là worker toàn cục: chúng khớp theo đường dẫn tệp trên bất kỳ máy chủ nào. Vì một worker toàn cục không có tập request cố định để đối chiếu, việc kết hợp `WithWorkerMatcher()` với worker toàn cục là lỗi cấu hình và sẽ bị `Init()` từ chối.

## Tùy chọn theo từng request

`Server.ServeHTTP()` chấp nhận các `RequestOption` để ghi đè cấu hình máy chủ cho một request đơn lẻ, ví dụ `WithRequestDocumentRoot()`, `WithRequestSplitPath()`, `WithRequestEnv()` hoặc `WithRequestLogger()`.

## Tương thích với API trước khi có Server

Hàm cấp gói `frankenphp.ServeHTTP()` vẫn tiếp tục hoạt động mà không cần đăng ký máy chủ nào: các request tạo bằng `frankenphp.NewRequestWithContext()` sẽ chạy trên một máy chủ dự phòng nội bộ mang cấu hình toàn cục. Mã nguồn mới nên ưu tiên sử dụng các thực thể `Server` tường minh.
