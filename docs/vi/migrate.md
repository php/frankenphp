---
title: Chuyển đổi từ Nginx và PHP-FPM sang FrankenPHP
description: Hướng dẫn từng bước chuyển đổi một ứng dụng PHP từ kiến trúc Nginx cùng PHP-FPM sang FrankenPHP, bao gồm Caddyfile, php.ini, thread và Docker.
---

# Chuyển đổi từ Nginx/PHP-FPM

FrankenPHP thay thế cả máy chủ web (Nginx, Apache) lẫn PHP-FPM bằng một tệp nhị phân duy nhất.
Hướng dẫn này trình bày quy trình chuyển đổi cơ bản cho một ứng dụng PHP điển hình.

## Những điểm khác biệt chính

| Thiết lập PHP-FPM                 | Tương đương trong FrankenPHP                              |
| --------------------------------- | --------------------------------------------------------- |
| Nginx/Apache + PHP-FPM            | Tệp nhị phân `frankenphp` duy nhất                        |
| Cấu hình pool `php-fpm.conf`      | [Tùy chọn toàn cục `frankenphp`](config.md#cấu-hình-caddyfile) |
| Khối `server {}` của Nginx        | Khối site trong `Caddyfile`                               |
| `php_value` / `php_admin_value`   | [Chỉ thị `php_ini` trong Caddyfile](config.md#cấu-hình-php) |
| `pm = static` / `pm.max_children` | `num_threads`                                             |
| `pm = dynamic`                    | [`max_threads auto`](performance.md#max_threads)          |
| Lọc request ở máy chủ web         | Route và matcher của Caddy                                |

## Lọc HTTP request

Khi chuyển đổi từ gói Nginx hoặc Apache mặc định, hãy kiểm tra lại mọi quy tắc lọc request vốn được máy chủ web thực hiện trước khi chuyển request cho PHP-FPM.
FrankenPHP được xây dựng trên nền Caddy, nên các phương thức và header HTTP hợp lệ sẽ đi qua quy trình định tuyến thông thường của Caddy trừ khi `Caddyfile` của bạn hoặc một proxy phía trước từ chối chúng.

Ví dụ, một số máy chủ web mặc định từ chối các request `TRACE`.
Nếu ứng dụng của bạn cần giữ hành vi đó, hãy thêm một matcher tường minh trước `php_server`:

```caddyfile
example.com {
    @trace method TRACE
    respond @trace 405

    root /var/www/app/public
    php_server
}
```

Hãy áp dụng cách tiếp cận tương tự cho bất kỳ chính sách phương thức hay header nghiêm ngặt nào mà máy chủ web cũ của bạn từng áp đặt.
Điều tương tự cũng đúng với tên request header: một số máy chủ web hoặc proxy sẽ từ chối hoặc loại bỏ các tên trường HTTP hợp lệ nhưng ít gặp trước khi PHP-FPM nhận được, trong khi FrankenPHP có thể chuyển tiếp chúng tới ứng dụng PHP.

## Bước 1: thay thế cấu hình máy chủ web

Một cấu hình Nginx + PHP-FPM điển hình:

```nginx
# /etc/nginx/sites-available/example.com
server {
    listen 80;
    server_name example.com;
    root /var/www/app/public;
    index index.php;

    location / {
        try_files $uri $uri/ /index.php$is_args$args;
    }

    location ~ \.php$ {
        fastcgi_pass unix:/run/php/php-fpm.sock;
        fastcgi_param SCRIPT_FILENAME $document_root$fastcgi_script_name;
        include fastcgi_params;
    }
}
```

Trở thành một tệp `Caddyfile` duy nhất:

```caddyfile
example.com {
    root /var/www/app/public
    php_server
}
```

Chỉ cần vậy thôi. Chỉ thị `php_server` đã xử lý định tuyến PHP, hành vi tương tự `try_files` và phục vụ tệp tĩnh.

## Bước 2: chuyển đổi cấu hình PHP

Tệp `php.ini` hiện có của bạn hoạt động nguyên trạng. Xem [Cấu hình](config.md) để biết nơi đặt tệp tùy theo phương pháp cài đặt.

Có một thiết lập thay đổi ý nghĩa: `max_execution_time` tính theo thời gian thực (wall time) trong FrankenPHP, trong khi các bản build không ZTS của PHP-FPM trên Linux tính theo thời gian CPU.
Thời gian chờ truy vấn cơ sở dữ liệu, gọi HTTP, `sleep()` hay chờ khóa tệp session giờ đây đều được tính vào giới hạn này, nên giá trị vốn tinh chỉnh cho PHP-FPM có thể sẽ quá thấp.

Bạn cũng có thể đặt trực tiếp các chỉ thị ngay trong `Caddyfile`:

```caddyfile
{
    frankenphp {
        php_ini memory_limit 256M
        php_ini max_execution_time 30
    }
}

example.com {
    root /var/www/app/public
    php_server
}
```

## Bước 3: điều chỉnh kích thước pool

Trong PHP-FPM, bạn tinh chỉnh `pm.max_children` để kiểm soát số lượng tiến trình worker.
Trong FrankenPHP, tham số tương đương là `num_threads`:

```caddyfile
{
    frankenphp {
        num_threads 16
    }
}
```

Mặc định, FrankenPHP khởi chạy 2 thread trên mỗi CPU. Để tự động mở rộng tương tự `pm = dynamic` của PHP-FPM:

```caddyfile
{
    frankenphp {
        num_threads 4
        max_threads auto
    }
}
```

## Bước 4: chuyển đổi Docker

Một thiết lập Docker PHP-FPM điển hình gồm hai container (Nginx + PHP-FPM) có thể được thay thế bằng một container duy nhất:

**Trước:**

```yaml
# compose.yaml
services:
  nginx:
    image: nginx:1
    volumes:
      # gắn cấu hình Nginx vào container
      - ./config:/etc/nginx/conf.d
      - .:/var/www/app
    ports:
      - "80:80"
      - "443:443"

  php:
    image: php:8.5-fpm
    volumes:
      - .:/var/www/app
```

**Sau:**

```yaml
# compose.yaml
services:
  php:
    image: dunglas/frankenphp:1-php8.5
    volumes:
      - .:/var/www/app
      # gắn Caddyfile vào container
      - ./config:/etc/frankenphp
      - caddy_data:/data
      - caddy_config:/config
    ports:
      - "80:80"
      - "443:443"
      - "443:443/udp"

volumes:
  caddy_data:
  caddy_config:
```

Nếu cần thêm PHP extension, xem [Build Docker image tùy chỉnh](docker.md#cách-cài-đặt-thêm-php-extension).

Với các cấu hình Docker chuyên biệt theo framework, xem [Symfony Docker](https://github.com/dunglas/symfony-docker) và [chạy Laravel với Docker image FrankenPHP](laravel.md#chạy-laravel-với-docker-image-frankenphp).

## Bước 5: cân nhắc chế độ worker (tùy chọn)

Ở [chế độ cổ điển](classic.md), FrankenPHP hoạt động giống PHP-FPM: mỗi request khởi động lại ứng dụng từ đầu. Đây là điểm khởi đầu an toàn khi chuyển đổi.

Để đạt hiệu năng cao hơn, bạn có thể chuyển sang [chế độ worker](worker.md), nơi ứng dụng chỉ khởi động một lần và nằm sẵn trong bộ nhớ:

```caddyfile
example.com {
    root /var/www/app/public
    php_server {
        root /var/www/app/public
        worker index.php 4
    }
}
```

> [!CAUTION]
>
> Chế độ worker giữ ứng dụng của bạn trong bộ nhớ giữa các request. Hãy đảm bảo mã nguồn không dựa vào giả định rằng trạng thái toàn cục luôn được đặt lại sau mỗi request. Các framework như [Symfony](worker.md#chế-độ-worker-cho-symfony), [Laravel](laravel.md#laravel-octane) và [API Platform](https://api-platform.com) đã hỗ trợ gốc chế độ này.

## Những thành phần bạn có thể gỡ bỏ

Sau khi chuyển đổi, bạn không còn cần đến:

- Nginx hoặc Apache
- PHP-FPM (dịch vụ/tiến trình `php-fpm`)
- Cấu hình FastCGI
- Tự quản lý chứng chỉ TLS (Caddy tự động xử lý việc này)
