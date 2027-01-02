---
title: Biên dịch FrankenPHP từ mã nguồn với libphp.so
description: Biên dịch FrankenPHP từ mã nguồn trên Linux, macOS, FreeBSD và Windows, liên kết PHP dưới dạng thư viện chia sẻ qua xcaddy hoặc go build, đồng thời thêm Caddy module và extension tùy chỉnh.
---

# Biên dịch từ mã nguồn

Tài liệu này hướng dẫn cách tạo tệp nhị phân FrankenPHP nạp PHP dưới dạng thư viện chia sẻ (shared library).
Đây là phương pháp được khuyến nghị.

Ngoài ra, bạn cũng có thể tạo [bản build tĩnh hoàn toàn hoặc gần như tĩnh](static.md).

> [!NOTE]
>
> Để biên dịch FrankenPHP trên Windows, hãy làm theo [mục Phát triển trên Windows trong tài liệu đóng góp](https://frankenphp.dev/docs/contributing/#windows-development).

## Cài đặt PHP

FrankenPHP tương thích với PHP 8.2 trở lên.

Chỉ các [phiên bản PHP được hỗ trợ bởi dự án PHP](https://www.php.net/supported-versions) mới được hỗ trợ, và chỉ bản phát hành vá lỗi mới nhất của chúng: PHP phát hành các bản vá lỗi và bảo mật trong các bản phát hành vá lỗi mới.

### Với Homebrew (Linux và Mac)

Cách đơn giản nhất để cài đặt phiên bản `libphp` tương thích với FrankenPHP là sử dụng các gói ZTS do [Homebrew PHP](https://github.com/shivammathur/homebrew-php) cung cấp.

Trước tiên, nếu chưa cài, hãy cài đặt [Homebrew](https://brew.sh).

Sau đó, cài đặt biến thể ZTS của PHP, Brotli (tùy chọn, để hỗ trợ nén) và watcher (tùy chọn, để phát hiện thay đổi tệp):

```console
brew install shivammathur/php/php-zts brotli watcher
brew link --overwrite --force shivammathur/php/php-zts
```

### Tự biên dịch PHP

Ngoài ra, bạn có thể biên dịch PHP từ mã nguồn với các tùy chọn cần thiết cho FrankenPHP theo các bước sau.

Trước tiên, [tải mã nguồn PHP](https://www.php.net/downloads) và giải nén:

```console
tar xf php-*
cd php-*/
```

Tiếp theo, chạy script `configure` với các tùy chọn phù hợp cho nền tảng của bạn.
Các cờ `./configure` dưới đây là bắt buộc, nhưng bạn có thể thêm các cờ khác, chẳng hạn để biên dịch thêm extension hoặc tính năng bổ sung.

#### Linux và FreeBSD

```console
./configure \
    --enable-embed \
    --enable-zts \
    --disable-zend-signals \
    --enable-zend-max-execution-timers
```

#### Mac

Sử dụng trình quản lý gói [Homebrew](https://brew.sh/) để cài các thư viện phụ thuộc bắt buộc và tùy chọn:

```console
brew install libiconv bison brotli re2c pkg-config watcher
echo 'export PATH="/opt/homebrew/opt/bison/bin:$PATH"' >> ~/.zshrc
```

Sau đó chạy script configure:

```console
./configure \
    --enable-embed \
    --enable-zts \
    --disable-zend-signals \
    --with-iconv=/opt/homebrew/opt/libiconv/
```

#### Biên dịch PHP

Cuối cùng, biên dịch và cài đặt PHP:

```console
make -j"$(getconf _NPROCESSORS_ONLN)"
sudo make install
```

## Cài đặt các thư viện phụ thuộc tùy chọn

Một số tính năng của FrankenPHP phụ thuộc vào các thư viện hệ thống tùy chọn cần được cài đặt.
Ngoài ra, bạn có thể tắt các tính năng này bằng cách truyền build tag cho trình biên dịch Go.

| Tính năng                          | Thư viện phụ thuộc                                                                                                    | Build tag để tắt |
| ---------------------------------- | --------------------------------------------------------------------------------------------------------------------- | ---------------- |
| Nén Brotli                         | [Brotli](https://github.com/google/brotli)                                                                            | nobrotli         |
| Khởi động lại worker khi tệp đổi   | [Watcher C](https://github.com/e-dant/watcher/tree/release/watcher-c)                                                 | nowatcher        |
| [Mercure](mercure.md)              | [Thư viện Mercure Go](https://pkg.go.dev/github.com/dunglas/mercure) (tự động cài đặt, giấy phép AGPL)                | nomercure        |

## Biên dịch ứng dụng Go

Bây giờ bạn có thể build tệp nhị phân cuối cùng.

### Sử dụng xcaddy

Cách được khuyến nghị là dùng [xcaddy](https://github.com/caddyserver/xcaddy) để biên dịch FrankenPHP.
`xcaddy` cũng giúp dễ dàng bổ sung [các Caddy module tùy chỉnh](https://caddyserver.com/docs/modules/) và các FrankenPHP extension:

```console
CGO_ENABLED=1 \
XCADDY_GO_BUILD_FLAGS="-ldflags='-w -s' -tags=nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim" \
CGO_CFLAGS=$(php-config --includes) \
CGO_LDFLAGS="$(php-config --ldflags) $(php-config --libs)" \
xcaddy build \
    --output frankenphp \
    --with github.com/dunglas/frankenphp/caddy \
    --with github.com/dunglas/mercure/caddy \
    --with github.com/dunglas/vulcain/caddy \
    --with github.com/dunglas/caddy-cbrotli
    # Thêm các Caddy module và FrankenPHP extension bổ sung tại đây
    # tùy chọn, nếu bạn muốn biên dịch từ mã nguồn frankenphp cục bộ của mình:
    # --with github.com/dunglas/frankenphp=$(pwd) \
    # --with github.com/dunglas/frankenphp/caddy=$(pwd)/caddy

```

Để build không kèm Brotli, thêm `nobrotli` vào `XCADDY_GO_BUILD_FLAGS` và xóa
`--with github.com/dunglas/caddy-cbrotli` khỏi lệnh trên.
Build tag này tắt hỗ trợ Brotli của FrankenPHP, nhưng không loại bỏ các Caddy module được thêm tường minh.
Nếu giữ lại module `caddy-cbrotli`, bạn vẫn cần thư viện Brotli, ngay cả khi dùng `nobrotli`.

> [!TIP]
>
> Nếu bạn đang sử dụng musl libc (mặc định trên Alpine Linux) cùng Symfony,
> bạn có thể cần tăng kích thước stack mặc định.
> Nếu không, bạn có thể gặp lỗi như `PHP Fatal error: Maximum call stack size of 83360 bytes reached during compilation. Try splitting expression`
>
> Để khắc phục, hãy đổi biến môi trường `XCADDY_GO_BUILD_FLAGS` thành dạng như
> `XCADDY_GO_BUILD_FLAGS=$'-ldflags "-w -s -extldflags \'-Wl,-z,stack-size=0x80000\'"'`
> (điều chỉnh giá trị kích thước stack theo nhu cầu ứng dụng của bạn).

### Không sử dụng xcaddy

Ngoài ra, bạn có thể biên dịch FrankenPHP mà không cần `xcaddy` bằng cách gọi trực tiếp lệnh `go`:

```console
curl -L https://github.com/php/frankenphp/archive/refs/heads/main.tar.gz | tar xz
cd frankenphp-main/caddy/frankenphp
CGO_CFLAGS=$(php-config --includes) CGO_LDFLAGS="$(php-config --ldflags) $(php-config --libs)" go build -tags=nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim
```

Để build không kèm Brotli, thêm `nobrotli` vào danh sách `-tags` ở trên.
Cách này cũng loại bỏ Brotli Caddy module được lệnh đi kèm import, nên không cần thư viện Brotli.
