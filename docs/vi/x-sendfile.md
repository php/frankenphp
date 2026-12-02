---
title: Phục vụ tệp kích thước lớn với X-Sendfile và X-Accel-Redirect trong FrankenPHP
description: Cấu hình FrankenPHP để ủy quyền gửi tệp tĩnh kích thước lớn cho máy chủ web sau khi chạy mã PHP, sử dụng header X-Sendfile hoặc X-Accel-Redirect.
---

# Phục vụ tệp tĩnh kích thước lớn hiệu quả (`X-Sendfile`/`X-Accel-Redirect`)

Thông thường, các tệp tĩnh có thể được máy chủ web phục vụ trực tiếp,
nhưng đôi khi bạn cần thực thi một đoạn mã PHP trước khi gửi chúng đi:
kiểm soát quyền truy cập, thống kê, thêm HTTP header tùy chỉnh...

Đáng tiếc là việc dùng PHP để đọc và gửi tệp tĩnh kích thước lớn kém hiệu quả hơn nhiều so với
để máy chủ web trực tiếp xử lý (tốn nhiều bộ nhớ, giảm hiệu năng...).

FrankenPHP cho phép bạn ủy quyền việc gửi tệp tĩnh lại cho máy chủ web
**sau khi** đã thực thi đoạn mã PHP tùy chỉnh.

Để làm điều đó, ứng dụng PHP của bạn chỉ cần đặt một HTTP header tùy chỉnh
chứa đường dẫn tới tệp cần phục vụ. FrankenPHP sẽ lo phần còn lại.

Tính năng này được gọi là **`X-Sendfile`** trên Apache, và **`X-Accel-Redirect`** trên NGINX.

Trong các ví dụ bên dưới, chúng ta giả định thư mục gốc phục vụ web (document root) của dự án là `public/`,
và bạn muốn dùng PHP để kiểm soát việc phục vụ các tệp nằm ngoài `public/`,
trong một thư mục tên là `private-files/`.

## Cấu hình X-Accel-Redirect trong Caddyfile của FrankenPHP

Trước tiên, hãy thêm cấu hình sau vào `Caddyfile` để bật tính năng này:

```patch
	root public/
	# ...

+	# Cần thiết cho Symfony, Laravel và các dự án khác dùng thành phần Symfony HttpFoundation
+	request_header X-Sendfile-Type x-accel-redirect
+	request_header X-Accel-Mapping ../private-files=/private-files
+
+	intercept {
+		@accel header X-Accel-Redirect *
+		handle_response @accel {
+			root private-files/
+			rewrite * {resp.header.X-Accel-Redirect}
+			method * GET
+
+			# Xóa header X-Accel-Redirect do PHP đặt để tăng tính bảo mật
+			header -X-Accel-Redirect
+
+			file_server
+		}
+	}

	php_server
```

## PHP thuần

Đặt đường dẫn tương đối của tệp (tính từ `private-files/`) làm giá trị cho header `X-Accel-Redirect`:

```php
header('X-Accel-Redirect: file.txt');
```

## Dự án sử dụng thành phần Symfony HttpFoundation (Symfony, Laravel, Drupal...)

Xem [tài liệu Symfony](symfony.md#phục-vụ-tệp-tĩnh-kích-thước-lớn-x-sendfile) để biết chi tiết cách dùng tính năng này với Symfony HttpFoundation.
