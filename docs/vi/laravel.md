---
title: Chạy Laravel với FrankenPHP (Docker, Octane, tệp nhị phân độc lập)
description: Hướng dẫn chạy ứng dụng Laravel với FrankenPHP bằng Docker image, cài đặt cục bộ, Laravel Octane hoặc đóng gói thành tệp nhị phân độc lập.
---

# Laravel

## Chạy Laravel với Docker image FrankenPHP

Phục vụ ứng dụng web [Laravel](https://laravel.com) bằng FrankenPHP rất đơn giản: bạn chỉ cần gắn (mount) thư mục dự án vào `/app` trong Docker image chính thức.

Chạy lệnh sau từ thư mục gốc của ứng dụng Laravel:

```console
docker run -p 80:80 -p 443:443 -p 443:443/udp -v $PWD:/app dunglas/frankenphp
```

Và tận hưởng!

## Cài đặt Laravel với FrankenPHP cục bộ

Ngoài ra, bạn có thể chạy các dự án Laravel với FrankenPHP trực tiếp trên máy cục bộ:

1. [Tải tệp nhị phân tương ứng với hệ điều hành của bạn](README.md#tệp-nhị-phân-độc-lập)
2. Thêm cấu hình sau vào một tệp mang tên `Caddyfile` trong thư mục gốc dự án Laravel:

   ```caddyfile
   # Caddyfile
   {
   	frankenphp
   }

   # Tên miền máy chủ của bạn
   localhost {
   	# Đặt thư mục gốc web là public/
   	root public/
   	# Bật nén (tùy chọn)
   	encode zstd br gzip
   	# Thực thi các tệp PHP từ thư mục public/ và phục vụ tệp tĩnh
   	php_server {
   		try_files {path} index.php
   	}
   }
   ```

3. Khởi chạy FrankenPHP từ thư mục gốc dự án Laravel: `frankenphp run`

## Laravel Octane

Octane có thể được cài đặt thông qua trình quản lý gói Composer:

```console
composer require laravel/octane
```

Sau khi cài đặt Octane, chạy lệnh Artisan `octane:install` để tạo tệp cấu hình của Octane trong ứng dụng của bạn:

```console
php artisan octane:install --server=frankenphp
```

Máy chủ Octane có thể được khởi động qua lệnh Artisan `octane:frankenphp`:

```console
php artisan octane:frankenphp
```

Lệnh `octane:frankenphp` chấp nhận các tùy chọn sau:

- `--host`: Địa chỉ IP mà máy chủ lắng nghe (mặc định: `127.0.0.1`)
- `--port`: Cổng hoạt động của máy chủ (mặc định: `8000`)
- `--admin-port`: Cổng hoạt động của admin server (mặc định: `2019`)
- `--workers`: Số lượng worker sẵn sàng xử lý request (mặc định: `auto`)
- `--max-requests`: Số request tối đa xử lý trước khi tải lại máy chủ (mặc định: `500`)
- `--caddyfile`: Đường dẫn tới `Caddyfile` của FrankenPHP (mặc định: [`Caddyfile` mẫu trong Laravel Octane](https://github.com/laravel/octane/blob/2.x/src/Commands/stubs/Caddyfile))
- `--https`: Bật HTTPS, HTTP/2 và HTTP/3, đồng thời tự động tạo và gia hạn chứng chỉ
- `--http-redirect`: Bật chuyển hướng từ HTTP sang HTTPS (chỉ có hiệu lực khi truyền `--https`)
- `--watch`: Tự động tải lại máy chủ khi ứng dụng có thay đổi
- `--poll`: Sử dụng cơ chế thăm dò (polling) hệ thống tệp khi theo dõi thay đổi qua mạng
- `--log-level`: Ghi log từ mức độ chỉ định trở lên bằng logger gốc của Caddy

> [!TIP]
> Để nhận log JSON có cấu trúc (hữu ích khi dùng các công cụ phân tích log), hãy truyền tường minh tùy chọn `--log-level`.

Xem thêm [cách sử dụng Mercure với Octane](#hỗ-trợ-mercure).

Tìm hiểu thêm về [Laravel Octane trong tài liệu chính thức](https://laravel.com/docs/octane).

## Ứng dụng Laravel dưới dạng tệp nhị phân độc lập

Sử dụng [tính năng nhúng ứng dụng của FrankenPHP](embed.md), bạn có thể phân phối các ứng dụng Laravel
dưới dạng tệp nhị phân độc lập.

Làm theo các bước sau để đóng gói ứng dụng Laravel thành tệp nhị phân độc lập cho Linux:

1. Tạo tệp `static-build.Dockerfile` trong repository ứng dụng của bạn:

   ```dockerfile
   # static-build.Dockerfile
   FROM --platform=linux/amd64 dunglas/frankenphp:static-builder-gnu
   # Nếu bạn dự định chạy tệp nhị phân trên hệ thống musl-libc, hãy dùng static-builder-musl thay thế

   # Sao chép ứng dụng của bạn
   WORKDIR /go/src/app/dist/app
   COPY . .

   # Xóa các tệp kiểm thử và tệp không cần thiết để tiết kiệm dung lượng
   # Ngoài ra, bạn có thể thêm các tệp này vào .dockerignore
   RUN rm -Rf tests/

   # Sao chép tệp .env
   RUN cp .env.example .env
   # Chỉnh APP_ENV và APP_DEBUG sẵn sàng cho production
   RUN sed -i'' -e 's/^APP_ENV=.*/APP_ENV=production/' -e 's/^APP_DEBUG=.*/APP_DEBUG=false/' .env

   # Thực hiện các thay đổi khác cho tệp .env nếu cần

   # Cài đặt các gói phụ thuộc
   RUN composer install --ignore-platform-reqs --no-dev -a

   # Build tệp nhị phân tĩnh
   WORKDIR /go/src/app/
   RUN EMBED=dist/app/ ./build-static.sh
   ```

   > [!CAUTION]
   >
   > Một số tệp `.dockerignore`
   > sẽ bỏ qua thư mục `vendor/` và các tệp `.env`. Hãy đảm bảo điều chỉnh hoặc xóa tệp `.dockerignore` trước khi build.

2. Build image:

   ```console
   docker build -t static-laravel-app -f static-build.Dockerfile .
   ```

3. Trích xuất tệp nhị phân:

   ```console
   docker cp $(docker create --name static-laravel-app-tmp static-laravel-app):/go/src/app/dist/frankenphp-linux-x86_64 frankenphp ; docker rm static-laravel-app-tmp
   ```

4. Tạo bộ nhớ đệm (cache):

   ```console
   frankenphp php-cli artisan optimize
   ```

5. Chạy migration cơ sở dữ liệu (nếu có):

   ```console
   frankenphp php-cli artisan migrate
   ```

6. Tạo khóa bí mật cho ứng dụng:

   ```console
   frankenphp php-cli artisan key:generate
   ```

7. Khởi chạy máy chủ:

   ```console
   frankenphp php-server
   ```

Ứng dụng của bạn đã sẵn sàng!

Tìm hiểu thêm về các tùy chọn khả dụng và cách build tệp nhị phân cho các hệ điều hành khác trong tài liệu [nhúng ứng dụng](embed.md).

### Thay đổi đường dẫn thư mục storage

Mặc định, Laravel lưu tệp tải lên, bộ nhớ đệm, log, v.v. trong thư mục `storage/` của ứng dụng.
Điều này không phù hợp cho ứng dụng nhúng vì mỗi phiên bản mới sẽ được giải nén vào một thư mục tạm khác nhau.

Hãy đặt biến môi trường `LARAVEL_STORAGE_PATH` (ví dụ trong tệp `.env`) hoặc gọi phương thức `Illuminate\Foundation\Application::useStoragePath()` để trỏ tới một thư mục bên ngoài thư mục tạm.

### Hỗ trợ Mercure

[Mercure](https://mercure.rocks) là cách tuyệt vời để bổ sung tính năng thời gian thực cho ứng dụng Laravel của bạn.
FrankenPHP [hỗ trợ sẵn Mercure ngay khi cài đặt](mercure.md).

Nếu bạn không dùng [Octane](#laravel-octane), hãy xem [tài liệu Mercure](mercure.md).

Nếu bạn đang dùng Octane, bạn có thể bật hỗ trợ Mercure bằng cách thêm các dòng sau vào tệp `config/octane.php`:

```php
// config/octane.php
// ...

return [
    // ...

    'mercure' => [
        'anonymous' => true,
        // Đơn vị phát hành (issuer) của access token và các khóa xác minh chúng
        'issuer' => <<<'CADDYFILE'
        https://localhost {
            publisher {
                jwt !ChangeThisMercureHubJWTSecretKey!
            }
            subscriber {
                jwt !ChangeThisMercureHubJWTSecretKey!
            }
        }
        CADDYFILE,
    ],
];
```

Octane ghi từng mục của mảng này thành một dòng `<key> <value>` trong khối `mercure` của `Caddyfile`, do đó bạn có thể dùng [mọi chỉ thị được Mercure hỗ trợ](https://mercure.rocks/docs/hub/config#directives) bên trong đó.
Các chỉ thị `publisher_jwt` và `subscriber_jwt` của hub 0.x chỉ hoạt động trong chế độ tương thích: thêm `'protocol_version_compatibility' => 8` vào mảng để tiếp tục sử dụng chúng trong quá trình chuyển đổi, xem [tài liệu Mercure](mercure.md#bật-mercure).

Để xuất bản và đăng ký nhận cập nhật, chúng tôi khuyến nghị dùng thư viện [Laravel Mercure Broadcaster](https://github.com/mvanduijker/laravel-mercure-broadcaster).
Ngoài ra, xem [tài liệu Mercure](mercure.md) để thực hiện bằng PHP và JavaScript thuần.

### Chạy Octane với tệp nhị phân độc lập

Bạn thậm chí có thể đóng gói các ứng dụng Laravel Octane thành tệp nhị phân độc lập!

Để làm điều này, hãy [cài đặt Octane đúng cách](#laravel-octane) và thực hiện các bước mô tả trong mục [Ứng dụng Laravel dưới dạng tệp nhị phân độc lập](#ứng-dụng-laravel-dưới-dạng-tệp-nhị-phân-độc-lập).

Sau đó, để khởi chạy FrankenPHP ở chế độ worker thông qua Octane, chạy:

```console
PATH="$PWD:$PATH" frankenphp php-cli artisan octane:frankenphp
```

> [!CAUTION]
>
> Để lệnh hoạt động, tệp nhị phân độc lập **bắt buộc** phải có tên là `frankenphp`
> vì Octane cần tìm một chương trình mang tên `frankenphp` nằm trong `PATH`.
