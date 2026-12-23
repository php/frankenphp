---
title: Nhúng ứng dụng PHP thành tệp nhị phân độc lập với FrankenPHP
description: Cách đóng gói một ứng dụng PHP (bao gồm Symfony hoặc Laravel) thành tệp nhị phân tĩnh tự chứa cùng FrankenPHP, trình thông dịch PHP, các PHP extension và Caddy.
---

# Ứng dụng PHP dưới dạng tệp nhị phân độc lập

FrankenPHP có khả năng nhúng toàn bộ mã nguồn và tài nguyên của ứng dụng PHP vào một tệp nhị phân tĩnh, độc lập và tự thực thi.

Nhờ tính năng này, ứng dụng PHP có thể được phân phối dưới dạng một tệp nhị phân duy nhất bao gồm chính ứng dụng, trình thông dịch PHP và Caddy — một máy chủ web sẵn sàng cho production.

Tìm hiểu thêm về tính năng này [trong bài thuyết trình của Kévin tại SymfonyCon 2023](https://dunglas.dev/2023/12/php-and-symfony-apps-as-standalone-binaries/).

Để nhúng ứng dụng Laravel, hãy [đọc mục tài liệu chuyên biệt này](laravel.md#laravel-apps-as-standalone-binaries).

## Chuẩn bị ứng dụng của bạn

Trước khi tạo tệp nhị phân tự chứa, hãy đảm bảo ứng dụng đã sẵn sàng để nhúng.

Chẳng hạn, bạn nên:

- Cài đặt các gói phụ thuộc cho môi trường production của ứng dụng
- Xuất tối ưu autoloader (dump autoloader)
- Bật chế độ production cho ứng dụng (nếu có)
- Xóa các tệp không cần thiết như `.git` hay thư mục kiểm thử để giảm dung lượng tệp nhị phân cuối cùng

Ví dụ, với ứng dụng Symfony, bạn có thể dùng các lệnh sau:

```console
# Xuất dự án để loại bỏ .git/, v.v.
mkdir $TMPDIR/my-prepared-app
git archive HEAD | tar -x -C $TMPDIR/my-prepared-app
cd $TMPDIR/my-prepared-app

# Thiết lập các biến môi trường phù hợp
echo APP_ENV=prod > .env.local
echo APP_DEBUG=0 >> .env.local

# Xóa các tệp kiểm thử và tệp không cần thiết để tiết kiệm dung lượng
# Ngoài ra, bạn có thể gắn thuộc tính export-ignore cho chúng trong tệp .gitattributes
rm -Rf tests/

# Cài đặt các gói phụ thuộc
composer install --ignore-platform-reqs --no-dev -a

# Tối ưu hóa .env
composer dump-env prod
```

### Tùy chỉnh cấu hình

Để tùy chỉnh [cấu hình](config.md), bạn có thể đặt một tệp `Caddyfile` cùng một tệp `php.ini`
vào thư mục chính của ứng dụng chuẩn bị nhúng (`$TMPDIR/my-prepared-app` trong ví dụ trên).

## Tạo tệp nhị phân Linux

Cách dễ nhất để tạo tệp nhị phân Linux là dùng builder dựa trên Docker mà chúng tôi cung cấp.

1. Tạo tệp tên `static-build.Dockerfile` trong repository ứng dụng của bạn:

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
   > sẽ bỏ qua thư mục `vendor/` và các tệp `.env`. Hãy chắc chắn điều chỉnh hoặc xóa tệp `.dockerignore` trước khi build.

2. Build:

   ```console
   docker build -t static-app -f static-build.Dockerfile .
   ```

3. Trích xuất tệp nhị phân:

   ```console
   docker cp $(docker create --name static-app-tmp static-app):/go/src/app/dist/frankenphp-linux-x86_64 my-app ; docker rm static-app-tmp
   ```

Tệp nhị phân kết quả là tệp mang tên `my-app` trong thư mục hiện tại.

## Tạo tệp nhị phân cho các hệ điều hành khác

Nếu bạn không muốn dùng Docker, hoặc muốn build tệp nhị phân cho macOS, hãy sử dụng shell script mà chúng tôi cung cấp:

```console
git clone https://github.com/php/frankenphp
cd frankenphp
EMBED=/path/to/your/app ./build-static.sh
```

Tệp nhị phân kết quả là tệp mang tên `frankenphp-<os>-<arch>` trong thư mục `dist/`.

## Sử dụng tệp nhị phân

Thế là xong! Tệp `my-app` (hoặc `dist/frankenphp-<os>-<arch>` trên các hệ điều hành khác) chứa ứng dụng tự chứa của bạn!

Để khởi chạy ứng dụng web, chạy:

```console
./my-app php-server
```

Nếu ứng dụng của bạn chứa một [script worker](worker.md), hãy khởi chạy worker với lệnh đại loại như:

```console
./my-app php-server --worker public/index.php
```

Để bật HTTPS (chứng chỉ Let's Encrypt sẽ được tạo tự động), HTTP/2 và HTTP/3, hãy chỉ định tên miền cần dùng:

```console
./my-app php-server --domain localhost
```

Bạn cũng có thể chạy các script PHP CLI được nhúng trong tệp nhị phân của mình:

```console
./my-app php-cli bin/console
```

## Các PHP extension

Mặc định, script sẽ build các extension được yêu cầu bởi tệp `composer.json` của dự án bạn, nếu có.
Nếu tệp `composer.json` không tồn tại, các extension mặc định sẽ được build, như đã tài liệu hóa trong [mục bản build tĩnh](static.md).

Để tùy chỉnh các extension, hãy sử dụng biến môi trường `PHP_EXTENSIONS`.

## Tùy chỉnh bản build

[Đọc tài liệu về bản build tĩnh](static.md) để xem cách tùy chỉnh tệp nhị phân (các extension, phiên bản PHP...).

## Phân phối tệp nhị phân

Trên Linux, tệp nhị phân được tạo ra có thể được nén bằng [UPX](https://upx.github.io) bằng cách thiết lập biến môi trường `COMPRESS=1` tại thời điểm build.

Trên macOS, để giảm kích thước của tệp trước khi gửi đi, bạn có thể nén nó lại.
Chúng tôi khuyến nghị sử dụng `xz`.

## Bảo vệ mã nguồn

Tệp nhị phân lưu trữ ứng dụng dưới dạng một lưu trữ thông thường và giải nén nó vào một thư mục khi khởi động:
bất kỳ ai có tệp nhị phân đều có thể đọc các tệp PHP.

Để phân phối ứng dụng mà không cần mã nguồn của nó, hãy mã hóa ứng dụng bằng một trình mã hóa PHP trước khi nhúng.
Các tệp đã mã hóa chỉ chạy được với trình tải (loader) của trình mã hóa, thứ phải được biên dịch vào tệp nhị phân dưới dạng một PHP extension,
hoặc, với [bản build dựa trên glibc](static.md#glibc-based-mostly-static-build-with-dynamic-extension-support), được tải dưới dạng một dynamic extension.

[CaraPHPace](https://caraphpace.dev), một trình mã hóa thương mại được tạo ra bởi Kévin Dunglas, tác giả của FrankenPHP,
biên dịch trình tải của nó vào các bản build hoàn toàn tĩnh.
Xem [tài liệu của nó](https://caraphpace.dev/docs/frankenphp#static-binaries-embedding-the-application).
