---
title: Chạy Symfony với FrankenPHP (Docker, chế độ worker, hot reload)
description: Hướng dẫn chạy ứng dụng Symfony với FrankenPHP bằng Symfony Docker, cài đặt cục bộ, chế độ worker, hot reload, AssetMapper và X-Sendfile.
---

# Symfony

## Chạy Symfony với Symfony Docker

Đối với các dự án [Symfony](https://symfony.com), chúng tôi khuyến nghị sử dụng [Symfony Docker](https://github.com/dunglas/symfony-docker), bộ cấu hình Docker chính thức cho Symfony do chính tác giả FrankenPHP duy trì. Nó cung cấp một môi trường Docker hoàn chỉnh với FrankenPHP, HTTPS tự động, HTTP/2, HTTP/3 và hỗ trợ sẵn chế độ worker.

## Cài đặt Symfony với FrankenPHP cục bộ

Ngoài ra, bạn có thể chạy các dự án Symfony với FrankenPHP trực tiếp trên máy cục bộ:

1. [Cài đặt FrankenPHP](README.md#bắt-đầu-nhanh)
2. Thêm cấu hình sau vào một tệp tên là `Caddyfile` trong thư mục gốc dự án Symfony:

   ```caddyfile
   # Caddyfile
   # Tên miền máy chủ của bạn
   localhost

   root public/
   php_server {
   	# Bỏ qua việc tra cứu tệp index của thư mục, Symfony định tuyến mọi thứ qua index.php
   	try_files {path} index.php
   	# Tùy chọn: Bật chế độ worker để đạt hiệu năng tốt hơn
   	worker ./public/index.php
   }
   ```

   Xem [tài liệu tối ưu hóa hiệu năng](performance.md) để tinh chỉnh thêm.

3. Khởi chạy FrankenPHP từ thư mục gốc dự án Symfony: `frankenphp run`

## Chế độ worker của Symfony với FrankenPHP

Từ Symfony 7.4, chế độ worker của FrankenPHP được hỗ trợ gốc.

Với các phiên bản cũ hơn, hãy cài đặt gói FrankenPHP của [PHP Runtime](https://github.com/php-runtime/runtime):

```console
composer require runtime/frankenphp-symfony
```

Khởi chạy máy chủ ứng dụng bằng cách đặt biến môi trường `APP_RUNTIME` để sử dụng FrankenPHP Symfony Runtime:

```console
docker run \
    -e FRANKENPHP_CONFIG="worker ./public/index.php" \
    -e APP_RUNTIME=Runtime\\FrankenPhpSymfony\\Runtime \
    -v $PWD:/app \
    -p 80:80 -p 443:443 -p 443:443/udp \
    dunglas/frankenphp
```

Tìm hiểu thêm về [chế độ worker](worker.md).

### Kiểm tra mức độ tương thích với worker

[Igor PHP](https://github.com/igor-php/igor-php) là công cụ phân tích tĩnh (static linter) giúp quét các dự án Symfony để phát hiện rò rỉ trạng thái trước khi sự cố xảy ra trên production: các service thiếu `ResetInterface`, các thuộc tính lưu trạng thái không được đặt lại, biến `static` cục bộ thay đổi được, lời gọi `exit()`/`die()` và thao tác ghi vào biến siêu toàn cục. Công cụ này kiểm tra cả mã nguồn ứng dụng của bạn lẫn các service khai báo trong `vendor/`.

```console
composer require --dev igor-php/igor-php
vendor/bin/igor-php .
```

## Hot reload cho Symfony

Hot reload được bật mặc định trong [Symfony Docker](https://github.com/dunglas/symfony-docker).

Để dùng tính năng [hot reload](hot-reload.md) mà không qua Symfony Docker, hãy bật [Mercure](mercure.md) và thêm chỉ thị con `hot_reload` vào chỉ thị `php_server` trong `Caddyfile`:

```caddyfile
localhost

mercure {
	anonymous
}

root public/
php_server {
	hot_reload
	worker ./public/index.php
}
```

Tiếp theo, thêm đoạn mã sau vào tệp `templates/base.html.twig`:

```twig
{# templates/base.html.twig #}
{% if app.request.server.has('FRANKENPHP_HOT_RELOAD') %}
    <meta name="frankenphp-hot-reload:url" content="{{ app.request.server.get('FRANKENPHP_HOT_RELOAD') }}">
    <script src="https://cdn.jsdelivr.net/npm/idiomorph/dist/idiomorph.min.js"></script>
    <script src="https://cdn.jsdelivr.net/npm/frankenphp-hot-reload/+esm" type="module"></script>
{% endif %}
```

Cuối cùng, chạy `frankenphp run` từ thư mục gốc dự án Symfony.

## Tài nguyên nén sẵn (Pre-compressing assets)

[Thành phần AssetMapper](https://symfony.com/doc/current/frontend/asset_mapper.html) của Symfony có thể nén sẵn tài nguyên bằng Brotli và Zstandard trong quá trình triển khai. FrankenPHP (thông qua `file_server` của Caddy) có thể phục vụ trực tiếp các tệp đã nén sẵn này, tránh tốn chi phí nén trực tiếp mỗi lần có request.

1. Biên dịch và nén tài nguyên của bạn:

   ```console
   php bin/console asset-map:compile
   ```

2. Cập nhật `Caddyfile` để phục vụ tài nguyên nén sẵn:

   ```caddyfile
   # Caddyfile
   localhost

   root public/

   handle /assets/* {
   	file_server {
   		precompressed zstd br gzip
   	}
   }

   php_server {
   	worker ./public/index.php
   }
   ```

Chỉ thị `precompressed` bảo Caddy tìm các phiên bản nén sẵn của tệp được yêu cầu (ví dụ `app.css.zst`, `app.css.br`) và phục vụ trực tiếp nếu client hỗ trợ.

## Phục vụ tệp tĩnh kích thước lớn (`X-Sendfile`)

FrankenPHP hỗ trợ [phục vụ tệp tĩnh kích thước lớn hiệu quả](x-sendfile.md) sau khi thực thi mã PHP (để kiểm soát truy cập, thống kê, v.v.).

Symfony HttpFoundation [hỗ trợ gốc tính năng này](https://symfony.com/doc/current/components/http_foundation.html#serving-files).
Sau khi [cấu hình `Caddyfile`](x-sendfile.md#cấu-hình-x-accel-redirect-trong-caddyfile-của-frankenphp), nó sẽ tự động xác định giá trị chính xác cho header `X-Accel-Redirect` và thêm vào response:

```php
use Symfony\Component\HttpFoundation\BinaryFileResponse;

BinaryFileResponse::trustXSendfileTypeHeader();
$response = new BinaryFileResponse(__DIR__.'/../private-files/file.txt');

// ...
```

## Ứng dụng Symfony dưới dạng tệp nhị phân độc lập

Sử dụng [tính năng nhúng ứng dụng của FrankenPHP](embed.md), bạn có thể phân phối các ứng dụng Symfony
dưới dạng tệp nhị phân độc lập.

Làm theo các bước sau để chuẩn bị và đóng gói ứng dụng Symfony của bạn:

1. Chuẩn bị ứng dụng:

   ```console
   # Xuất dự án để loại bỏ .git/, v.v.
   mkdir $TMPDIR/my-prepared-app
   git archive HEAD | tar -x -C $TMPDIR/my-prepared-app
   cd $TMPDIR/my-prepared-app

   # Thiết lập các biến môi trường phù hợp
   echo APP_ENV=prod > .env.local
   echo APP_DEBUG=0 >> .env.local

   # Xóa các tệp kiểm thử và tệp không cần thiết để tiết kiệm dung lượng
   # Ngoài ra, bạn có thể gắn thuộc tính export-ignore cho chúng trong .gitattributes
   rm -Rf tests/

   # Cài đặt các gói phụ thuộc
   composer install --ignore-platform-reqs --no-dev -a

   # Tối ưu hóa .env
   composer dump-env prod
   ```

2. Tạo tệp tên là `static-build.Dockerfile` trong repository ứng dụng của bạn:

   ```dockerfile
   # static-build.Dockerfile
   FROM --platform=linux/amd64 dunglas/frankenphp:static-builder-gnu
   # Nếu bạn dự định chạy tệp nhị phân trên hệ thống musl-libc, hãy dùng static-builder-musl thay thế

   # Sao chép ứng dụng của bạn
   WORKDIR /go/src/app/dist/app
   COPY . .

   # Build tệp nhị phân tĩnh
   WORKDIR /go/src/app/
   RUN EMBED=dist/app/ ./build-static.sh
   ```

   > [!CAUTION]
   >
   > Một số tệp `.dockerignore` (ví dụ [`.dockerignore` mặc định của Symfony Docker](https://github.com/dunglas/symfony-docker/blob/main/.dockerignore))
   > sẽ bỏ qua thư mục `vendor/` và các tệp `.env`. Hãy đảm bảo điều chỉnh hoặc xóa tệp `.dockerignore` trước khi build.

3. Build image:

   ```console
   docker build -t static-symfony-app -f static-build.Dockerfile .
   ```

4. Trích xuất tệp nhị phân:

   ```console
   docker cp $(docker create --name static-symfony-app-tmp static-symfony-app):/go/src/app/dist/frankenphp-linux-x86_64 my-app ; docker rm static-symfony-app-tmp
   ```

5. Khởi chạy máy chủ:

   ```console
   ./my-app php-server
   ```

Tìm hiểu thêm về các tùy chọn khả dụng và cách build tệp nhị phân cho các hệ điều hành khác trong tài liệu [nhúng ứng dụng](embed.md).
