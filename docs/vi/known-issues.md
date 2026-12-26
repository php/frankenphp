---
title: Các vấn đề đã biết, extension không tương thích và cách khắc phục trong FrankenPHP
description: Tài liệu tham khảo các hạn chế của FrankenPHP, bao gồm PHP extension không được hỗ trợ, lưu ý với musl libc, cấu hình TLS trong Docker với 127.0.0.1 và các script Composer @php.
---

# Các vấn đề đã biết

## Các PHP extension không được hỗ trợ

Các extension sau đã được xác nhận không tương thích với FrankenPHP:

| Tên                                                     | Lý do                                                                                   | Giải pháp thay thế                                                                                                                                                              |
| -------------------------------------------------------- | --------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [imap](https://www.php.net/manual/imap.installation.php) | Không an toàn đa thread                                                                         | [javanile/php-imap2](https://github.com/javanile/php-imap2), [webklex/php-imap](https://github.com/Webklex/php-imap), [ImapEngine](https://github.com/DirectoryTree/ImapEngine) |
| [pcov](https://github.com/krakjoe/pcov)                  | Không an toàn đa thread ([SIGSEGV ở chế độ cổ điển](https://github.com/krakjoe/pcov/issues/132)) | Thu thập độ phủ mã nguồn bằng CLI SAPI (chạy PHPUnit/Pest bên ngoài FrankenPHP)                                                                                                        |

## Các PHP extension có lỗi khi dùng chung

Các extension sau có lỗi đã biết và hành vi bất thường khi sử dụng cùng FrankenPHP:

| Tên                                                                                                                  | Vấn đề                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| --------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [blackfire](https://docs.blackfire.io/php/integrations/frankenphp#support)                                            | Không hỗ trợ theo dõi tệp cho worker (`watch`) và hot reload (`hot_reload`).                                                                                                                                                                                                                                                                                                                                                           |
| [imagick](https://github.com/Imagick/imagick)                                                                         | Các thread OpenMP của ImageMagick xung đột với thread của FrankenPHP, gây mất ổn định và sập tiến trình. Khắc phục bằng cách tắt đa thread của ImageMagick qua `\Imagick::setResourceLimit(\Imagick::RESOURCETYPE_THREAD, 1)` hoặc biên dịch ImageMagick với `--disable-openmp`. OpenMP đã được tắt sẵn trong các tệp nhị phân tĩnh và các gói `apt`/`apk`/`rpm` chính thức, do đó chỉ các Docker image và bản cài Homebrew bị ảnh hưởng. |
| [newrelic](https://docs.newrelic.com/docs/apm/agents/php-agent/getting-started/php-agent-compatibility-requirements/) | Yêu cầu phiên bản beta dành cho FrankenPHP. [Bản beta cho FrankenPHP](https://github.com/newrelic/newrelic-php-agent/tree/frankenphp-beta-1) hỗ trợ ZTS ở chế độ cổ điển và chế độ worker. [Yêu cầu quyền truy cập bản beta](https://github.com/newrelic/newrelic-php-agent/issues/864#issuecomment-4906998302).                                                                                                                                                  |

## Vượt giới hạn bộ nhớ cứng (hard memory limit) của PHP làm dừng toàn bộ máy chủ

Từ PHP 8.2.35, 8.3.36, 8.4.27 và 8.5.12, việc vượt quá `memory_limit` không còn dừng script ngay lập tức: lỗi nghiêm trọng "Allowed memory size exhausted" chỉ được phát sinh ở lần gọi hàm hoặc vòng lặp tiếp theo.
Nếu script cấp phát vượt qua giới hạn bộ nhớ cứng trước thời điểm đó, PHP sẽ thoát toàn bộ tiến trình.
Giới hạn cứng mặc định bằng gấp đôi `memory_limit` (hoặc `memory_limit` cộng thêm 1 GiB khi vượt 1 GiB) và có thể thay đổi bằng thiết lập INI `memory_hard_limit_percent`.

Mã nguồn tiếp tục chạy quá `memory_limit` có thể chạm ngưỡng này, chẳng hạn một lần cấp phát đơn lẻ lớn hơn `memory_limit` (như `array_merge()` trên các mảng lớn) hoặc nối chuỗi liên tiếp.

Với PHP-FPM, chỉ một tiến trình con bị mất.
FrankenPHP phục vụ toàn bộ request từ các thread trong một tiến trình duy nhất, nên mọi request đang xử lý sẽ bị mất và máy chủ dừng hẳn cho đến khi được khởi động lại.
Hãy chạy FrankenPHP dưới một trình giám sát (supervisor) có cơ chế tự động khởi động lại, chẳng hạn chính sách `restart` của Docker hoặc `Restart=` của systemd (đã được thiết lập sẵn trong các gói `deb` và `rpm`).

## get_browser

Hàm [get_browser()](https://www.php.net/manual/function.get-browser.php) có xu hướng giảm hiệu năng sau một thời gian chạy. Giải pháp khắc phục là lưu đệm (ví dụ bằng [APCu](https://www.php.net/manual/book.apcu.php)) kết quả theo từng User-Agent, vì các giá trị này mang tính tĩnh.

## Tệp nhị phân độc lập và Docker image dựa trên Alpine

Tệp nhị phân tĩnh hoàn toàn và các Docker image dựa trên Alpine (`dunglas/frankenphp:*-alpine`) sử dụng [musl libc](https://musl.libc.org/) thay vì [glibc và các thư viện tương đương](https://www.etalabs.net/compare_libcs.html) để giữ kích thước tệp nhị phân nhỏ gọn.
Điều này có thể dẫn đến một số vấn đề tương thích.
Cụ thể, cờ glob `GLOB_BRACE` [không khả dụng](https://www.php.net/manual/function.glob.php).

Hãy ưu tiên sử dụng biến thể GNU của tệp nhị phân tĩnh và các Docker image dựa trên Debian nếu bạn gặp sự cố.

## Thư mục gốc tài liệu (Document root) trên hệ thống tệp FAT

Trên Linux, các hệ thống tệp FAT (`vfat` và `msdos`) bỏ qua dấu chấm ở cuối tên tệp: một yêu cầu cho `/config.php.` sẽ mở `config.php`, và máy chủ tệp sẽ gửi mã nguồn của nó thay vì chạy nó.

Hãy lưu trữ thư mục gốc tài liệu trên một hệ thống tệp khác, chẳng hạn như ext4 hoặc XFS. Nếu không thể, hãy từ chối các đường dẫn này trước `php_server` trong `Caddyfile` của bạn:

```caddyfile
example.com {
	root /mnt/app/public

	@trailingDots path_regexp (?i)\.php\.+(/|$)
	respond @trailingDots 404

	php_server
}
```

Nếu `split` được đặt cho các extension khác, hãy thêm chúng vào biểu thức chính quy. Lệnh `php-server` không có tùy chọn tương đương: hãy sử dụng `Caddyfile` thay thế.

## Sử dụng `https://127.0.0.1` với Docker

Mặc định, FrankenPHP tự tạo chứng chỉ TLS cho `localhost`.
Đây là lựa chọn đơn giản và được khuyến nghị nhất cho phát triển cục bộ.

Nếu bạn thực sự muốn dùng `127.0.0.1` làm host thay thế, bạn có thể cấu hình để tạo chứng chỉ cho nó bằng cách đặt tên máy chủ là `127.0.0.1`.

Tuy nhiên, cách này chưa đủ khi dùng Docker do [cơ chế mạng của Docker](https://docs.docker.com/network/).
Bạn sẽ gặp lỗi TLS tương tự như `curl: (35) LibreSSL/3.3.6: error:1404B438:SSL routines:ST_CONNECT:tlsv1 alert internal error`.

Nếu bạn dùng Linux, giải pháp là sử dụng [driver mạng host](https://docs.docker.com/network/network-tutorial-host/):

```console
docker run \
    -e SERVER_NAME="127.0.0.1" \
    -v $PWD:/app/public \
    --network host \
    dunglas/frankenphp
```

Driver mạng host không được hỗ trợ trên Mac và Windows. Trên các nền tảng này, bạn cần dự đoán địa chỉ IP của container và thêm nó vào danh sách tên máy chủ.

Chạy `docker network inspect bridge` và xem khóa `Containers` để xác định địa chỉ IP cuối cùng đang được cấp trong trường `IPv4Address`, sau đó cộng thêm 1. Nếu chưa có container nào đang chạy, địa chỉ IP đầu tiên thường là `172.17.0.2`.

Tiếp theo, đưa địa chỉ này vào biến môi trường `SERVER_NAME`:

```console
docker run \
    -e SERVER_NAME="127.0.0.1, 172.17.0.3" \
    -v $PWD:/app/public \
    -p 80:80 -p 443:443 -p 443:443/udp \
    dunglas/frankenphp
```

> [!CAUTION]
>
> Nhớ thay thế `172.17.0.3` bằng địa chỉ IP thực tế sẽ được cấp cho container của bạn.

Bây giờ bạn có thể truy cập `https://127.0.0.1` từ máy host.

Nếu vẫn không được, hãy khởi chạy FrankenPHP ở chế độ gỡ lỗi để tìm nguyên nhân:

```console
docker run \
    -e CADDY_GLOBAL_OPTIONS="debug" \
    -e SERVER_NAME="127.0.0.1" \
    -v $PWD:/app/public \
    -p 80:80 -p 443:443 -p 443:443/udp \
    dunglas/frankenphp
```

## Các script Composer tham chiếu `@php`

Các [script Composer](https://getcomposer.org/doc/articles/scripts.md) có thể cần gọi một tệp nhị phân PHP cho một số tác vụ, ví dụ trong [dự án Laravel](laravel.md) để chạy `@php artisan package:discover --ansi`. Thao tác này [hiện bị lỗi](https://github.com/php/frankenphp/issues/483#issuecomment-1899890915) vì hai lý do:

- Composer không biết cách gọi tệp nhị phân FrankenPHP;
- Composer có thể chèn thiết lập PHP bằng cờ `-d` trong lệnh, vốn chưa được FrankenPHP hỗ trợ.

Để khắc phục tạm thời, bạn có thể tạo một shell script tại `/usr/local/bin/php` để lược bỏ các tham số chưa hỗ trợ rồi gọi FrankenPHP:

```bash
#!/usr/bin/env bash
# /usr/local/bin/php
args=("$@")
index=0
for i in "$@"
do
    if [ "$i" == "-d" ]; then
        unset 'args[$index]'
        unset 'args[$index+1]'
    fi
    index=$((index+1))
done

/usr/local/bin/frankenphp php-cli "${args[@]}"
```

Sau đó đặt biến môi trường `PHP_BINARY` trỏ tới đường dẫn script `php` của chúng ta và chạy Composer:

```console
export PHP_BINARY=/usr/local/bin/php
composer install
```

## Khắc phục sự cố TLS/SSL với tệp nhị phân tĩnh

Khi sử dụng tệp nhị phân tĩnh, bạn có thể gặp các lỗi liên quan đến TLS sau, ví dụ khi gửi email qua STARTTLS:

```text
Unable to connect with STARTTLS: stream_socket_enable_crypto(): SSL operation failed with code 5. OpenSSL Error messages:
error:80000002:system library::No such file or directory
error:80000002:system library::No such file or directory
error:80000002:system library::No such file or directory
error:0A000086:SSL routines::certificate verify failed
```

Vì tệp nhị phân tĩnh không đóng gói sẵn chứng chỉ TLS, bạn cần trỏ OpenSSL tới bộ chứng chỉ CA được cài đặt trên hệ thống cục bộ của mình.

Kiểm tra kết quả của [`openssl_get_cert_locations()`](https://www.php.net/manual/function.openssl-get-cert-locations.php),
để tìm nơi các chứng chỉ CA phải được cài đặt và lưu chúng tại vị trí này.

> [!WARNING]
>
> Ngữ cảnh Web và CLI có thể có thiết lập khác nhau.
> Hãy đảm bảo bạn chạy `openssl_get_cert_locations()` trong đúng ngữ cảnh.

[Các chứng chỉ CA trích xuất từ Mozilla có thể tải xuống trên trang web của cURL](https://curl.se/docs/caextract.html).

Ngoài ra, nhiều bản phân phối, bao gồm Debian, Ubuntu và Alpine cung cấp các gói có tên `ca-certificates` chứa các chứng chỉ này.

Bạn cũng có thể sử dụng `SSL_CERT_FILE` và `SSL_CERT_DIR` để gợi ý OpenSSL nơi tìm các chứng chỉ CA:

```console
# Đặt các biến môi trường cho chứng chỉ TLS
export SSL_CERT_FILE=/etc/ssl/certs/ca-certificates.crt
export SSL_CERT_DIR=/etc/ssl/certs
```
