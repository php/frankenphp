---
title: "Bản build tĩnh của FrankenPHP: máy chủ ứng dụng PHP một tệp nhị phân duy nhất"
description: Tạo tệp nhị phân FrankenPHP tĩnh hoặc gần như tĩnh tích hợp sẵn PHP và Caddy trên Linux và macOS, tùy chỉnh extension và nạp module động với glibc.
---

# Tạo bản build tĩnh

Thay vì phụ thuộc vào thư viện PHP cài đặt sẵn trên máy,
bạn có thể tạo một bản build tĩnh (static) hoặc gần như tĩnh (mostly static) của FrankenPHP nhờ dự án tuyệt vời [static-php-cli](https://github.com/crazywhalecc/static-php-cli) (dù tên gọi có chữ CLI, dự án này hỗ trợ tất cả các SAPI chứ không riêng CLI).

Với phương pháp này, một tệp nhị phân di động duy nhất sẽ chứa trọn trình thông dịch PHP, máy chủ web Caddy và FrankenPHP!

Các tệp thực thi tĩnh hoàn toàn không cần bất kỳ thư viện phụ thuộc nào và thậm chí có thể chạy trên [Docker image `scratch`](https://docs.docker.com/build/building/base-images/#create-a-minimal-base-image-using-scratch).
Tuy nhiên, chúng không thể nạp động các PHP extension (như Xdebug) và có một số giới hạn vì sử dụng musl libc.

Các tệp nhị phân gần như tĩnh chỉ yêu cầu `glibc` và có thể nạp động các extension.

Khi có thể, chúng tôi khuyến nghị sử dụng bản build gần như tĩnh dựa trên glibc.

FrankenPHP cũng hỗ trợ [nhúng ứng dụng PHP vào tệp nhị phân tĩnh](embed.md).

## Linux

Chúng tôi cung cấp sẵn các Docker image để build tệp nhị phân tĩnh cho Linux:

Các lệnh bên dưới chọn một nền tảng Linux khớp với kiến trúc máy của bạn để builder image có thể được nạp vào kho image cục bộ của Docker.

### Bản build tĩnh hoàn toàn dựa trên musl

Để tạo tệp nhị phân tĩnh hoàn toàn, chạy trên mọi bản phân phối Linux không cần thư viện phụ thuộc nhưng không hỗ trợ nạp động extension:

```console
docker buildx bake --load --set "*.platform=linux/$(uname -m)" static-builder-musl
docker run --rm -v "$PWD/output:/output" -e OUTPUT_DIR=/output -e SPC_LOGS_DIR=/output/log dunglas/frankenphp:static-builder-musl
cp "output/frankenphp-linux-$(uname -m)" frankenphp
```

Để đạt hiệu năng tốt hơn trong các kịch bản đồng thời cao, hãy cân nhắc sử dụng trình cấp phát bộ nhớ [mimalloc](https://github.com/microsoft/mimalloc).

```console
docker run --rm -v "$PWD/output:/output" -e OUTPUT_DIR=/output -e SPC_LOGS_DIR=/output/log -e MIMALLOC=1 dunglas/frankenphp:static-builder-musl
```

### Bản build gần như tĩnh dựa trên glibc (hỗ trợ nạp động extension)

Để tạo tệp nhị phân hỗ trợ nạp động PHP extension trong khi vẫn biên dịch tĩnh các extension đã chọn:

```console
docker buildx bake --load --set "*.platform=linux/$(uname -m)" static-builder-gnu
docker run --rm -v "$PWD/output:/output" -e OUTPUT_DIR=/output -e SPC_LOGS_DIR=/output/log dunglas/frankenphp:static-builder-gnu
cp "output/frankenphp-linux-$(uname -m)" frankenphp
```

Tệp nhị phân này hỗ trợ mọi phiên bản glibc từ 2.28 trở lên nhưng không chạy được trên các hệ thống dựa trên musl (như Alpine Linux).

Tệp nhị phân gần như tĩnh (trừ `glibc`) tạo ra có tên là `frankenphp` và nằm trong thư mục hiện tại.

Nếu quá trình build thất bại, log của `static-php-cli` nằm tại `output/log/`.

Nếu bạn muốn build tệp nhị phân tĩnh mà không dùng Docker, hãy xem hướng dẫn cho macOS bên dưới — cách đó cũng hoạt động trên Linux.

### Tùy chỉnh PHP extension trong bản build tĩnh

Mặc định, hầu hết các PHP extension phổ biến đều được biên dịch sẵn.
Danh sách mặc định nằm trong [`craft.yml`](https://github.com/php/frankenphp/blob/main/craft.yml).

Để giảm kích thước tệp nhị phân và thu hẹp bề mặt tấn công, bạn có thể chọn danh sách extension cần build bằng biến `PHP_EXTENSIONS`.

Ví dụ, chạy lệnh sau để chỉ build extension `opcache` và `pdo_sqlite`:

```console
docker run --rm -v "$PWD/output:/output" -e OUTPUT_DIR=/output -e SPC_LOGS_DIR=/output/log -e PHP_EXTENSIONS=opcache,pdo_sqlite dunglas/frankenphp:static-builder-musl
# ...
```

Để thêm các thư viện bổ sung tính năng cho những extension đã bật, bạn có thể truyền biến `PHP_EXTENSION_LIBS`:

```console
docker run --rm -v "$PWD/output:/output" -e OUTPUT_DIR=/output -e SPC_LOGS_DIR=/output/log \
  -e PHP_EXTENSIONS=gd \
  -e PHP_EXTENSION_LIBS=libjpeg,libwebp \
  dunglas/frankenphp:static-builder-musl
```

### Thêm Caddy module bổ sung

Để thêm các Caddy module bổ sung hoặc truyền các tham số khác cho [xcaddy](https://github.com/caddyserver/xcaddy), sử dụng biến `XCADDY_ARGS`:

```console
docker run --rm -v "$PWD/output:/output" -e OUTPUT_DIR=/output -e SPC_LOGS_DIR=/output/log \
  -e XCADDY_ARGS="--with github.com/darkweak/souin/plugins/caddy --with github.com/dunglas/caddy-cbrotli --with github.com/dunglas/mercure/caddy --with github.com/dunglas/vulcain/caddy" \
  dunglas/frankenphp:static-builder-musl
```

Trong ví dụ này, chúng ta thêm module HTTP cache [Souin](https://souin.io) cho Caddy cùng các module [cbrotli](https://github.com/dunglas/caddy-cbrotli), [Mercure](https://mercure.rocks) và [Vulcain](https://vulcain.rocks).

> [!TIP]
>
> Các module cbrotli, Mercure và Vulcain được tích hợp mặc định nếu `XCADDY_ARGS` rỗng hoặc không được đặt.
> Nếu bạn tùy chỉnh giá trị `XCADDY_ARGS`, bạn phải liệt kê tường minh chúng nếu vẫn muốn giữ lại.

Xem thêm cách [tùy chỉnh bản build tĩnh của FrankenPHP](#tùy-chỉnh-bản-build-tĩnh-của-frankenphp)

### GitHub token

Nếu gặp giới hạn tần suất (rate limit) của GitHub API, hãy đặt một GitHub Personal Access Token vào biến môi trường `GITHUB_TOKEN`:

```console
docker run --rm -v "$PWD/output:/output" -e OUTPUT_DIR=/output -e SPC_LOGS_DIR=/output/log -e GITHUB_TOKEN="xxx" dunglas/frankenphp:static-builder-musl
# ...
```

## macOS

Chạy script sau để tạo tệp nhị phân tĩnh cho macOS (bạn cần cài đặt [Homebrew](https://brew.sh/) trước):

```console
git clone https://github.com/php/frankenphp
cd frankenphp
./build-static.sh
```

Lưu ý: script này cũng hoạt động trên Linux (và có thể trên các hệ điều hành Unix khác), đồng thời được sử dụng nội bộ bên trong các Docker image mà chúng tôi cung cấp.

Chúng tôi chỉ phát hành sẵn tệp nhị phân macOS cho Apple Silicon. Trên máy Mac dùng chip Intel, hãy biên dịch từ mã nguồn bằng script này.

## Tùy chỉnh bản build tĩnh của FrankenPHP

Các biến môi trường sau có thể được truyền vào `docker run` và script `build-static.sh`
để tùy chỉnh bản build tĩnh:

- `FRANKENPHP_VERSION`: phiên bản FrankenPHP cần sử dụng
- `PHP_VERSION`: phiên bản PHP cần sử dụng
- `PHP_EXTENSIONS`: danh sách PHP extension cần build ([danh sách extension được hỗ trợ](https://static-php.dev/en/guide/extensions.html))
- `PHP_EXTENSION_LIBS`: các thư viện bổ sung để thêm tính năng cho extension
- `XCADDY_ARGS`: các tham số truyền cho [xcaddy](https://github.com/caddyserver/xcaddy), ví dụ để thêm Caddy module
- `EMBED`: đường dẫn tới ứng dụng PHP cần nhúng vào tệp nhị phân
- `CLEAN`: khi được thiết lập, `libphp` và toàn bộ thư viện phụ thuộc sẽ được build lại từ đầu (không dùng cache)
- `COMPRESS`: khi đặt là `1`, nén tệp nhị phân đầu ra bằng UPX (chỉ trên Linux; bị bỏ qua khi có `DEBUG_SYMBOLS`)
- `DEBUG_SYMBOLS`: khi được thiết lập, các ký hiệu gỡ lỗi (debug symbol) sẽ không bị lược bỏ mà được giữ lại trong tệp nhị phân
- `MIMALLOC`: (thử nghiệm, chỉ trên Linux) thay thế mallocng của musl bằng [mimalloc](https://github.com/microsoft/mimalloc) để cải thiện hiệu năng. Chúng tôi chỉ khuyến nghị tùy chọn này cho bản build hướng tới musl; với glibc, hãy tắt tùy chọn này và sử dụng [`LD_PRELOAD`](https://microsoft.github.io/mimalloc/overrides.html) khi chạy tệp nhị phân.
- `RELEASE`: (chỉ dành cho nhóm duy trì) khi được thiết lập, tệp nhị phân đầu ra sẽ được tải lên GitHub
- `LIBC`: (chỉ trên Linux) `musl` cho tệp nhị phân tĩnh hoàn toàn (mặc định), hoặc `gnu` để liên kết
  động với glibc của hệ thống. Đây là cách viết gọn cho `SPC_TARGET` và `SPC_TOOLCHAIN` của `static-php-cli`,
  vốn vẫn có thể được thiết lập trực tiếp; chúng phải là biến môi trường thực sự
  vì `static-php-cli` phân giải toolchain trước khi đọc `craft.yml`.
  Giá trị mặc định `musl` nhắm tới tập lệnh CPU cơ sở của kiến trúc (`x86_64-linux-musl` hoặc `aarch64-linux-musl`)
  để tệp nhị phân chạy được trên mọi CPU; đặt `SPC_TARGET=native-native-musl` nếu muốn tối ưu riêng cho máy build.

## Nạp động PHP extension trong tệp nhị phân tĩnh

Với các tệp nhị phân dựa trên glibc hoặc macOS, bạn có thể nạp động các PHP extension. Tuy nhiên, các extension này phải được biên dịch với hỗ trợ ZTS.
Vì hầu hết trình quản lý gói hiện chưa cung cấp phiên bản ZTS cho extension, bạn sẽ cần tự biên dịch chúng.

Để làm điều này, bạn có thể chạy container Docker `static-builder-gnu`, truy cập vào bên trong và biên dịch extension với `./configure --with-php-config=/go/src/app/dist/buildroot/bin/php-config`.

Các bước ví dụ cho [extension Xdebug](https://xdebug.org):

```console
docker buildx bake --load --set "*.platform=linux/$(uname -m)" static-builder-gnu
docker run --rm -v "$PWD/dist:/go/src/app/dist" -v "$PWD/output:/output" -e OUTPUT_DIR=/output -e SPC_LOGS_DIR=/output/log dunglas/frankenphp:static-builder-gnu
docker run --rm -it -v "$PWD/dist:/go/src/app/dist" dunglas/frankenphp:static-builder-gnu /bin/bash
cd /go/src/app/dist/buildroot/bin
git clone https://github.com/xdebug/xdebug.git && cd xdebug
../phpize
./configure --with-php-config=/go/src/app/dist/buildroot/bin/php-config
make
exit
cp dist/buildroot/bin/xdebug/modules/xdebug.so xdebug-zts.so
cp "output/frankenphp-linux-$(uname -m)" frankenphp
```

Thao tác trên sẽ tạo ra `frankenphp` và `xdebug-zts.so` trong thư mục hiện tại.
Nếu bạn chuyển `xdebug-zts.so` vào thư mục extension của mình, thêm `zend_extension=xdebug-zts.so` vào `php.ini` rồi chạy FrankenPHP, Xdebug sẽ được nạp.
