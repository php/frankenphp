---
title: Cấu hình FrankenPHP với Caddyfile, php.ini và biến môi trường
description: Cấu hình FrankenPHP và Caddy bằng Caddyfile, JSON hoặc biến môi trường, bao gồm tinh chỉnh PHP runtime, chế độ worker, theo dõi tệp và các tùy chọn module.
---

# Cấu hình

FrankenPHP, Caddy cũng như các module [Mercure](mercure.md) và [Vulcain](https://vulcain.rocks) đều có thể được cấu hình bằng [các định dạng do Caddy hỗ trợ](https://caddyserver.com/docs/getting-started#your-first-config).

Định dạng phổ biến nhất là `Caddyfile`, một định dạng văn bản đơn giản và dễ đọc.
Mặc định, FrankenPHP sẽ tìm tệp `Caddyfile` trong thư mục hiện tại.
Bạn có thể chỉ định đường dẫn tùy chỉnh bằng tùy chọn `-c` hoặc `--config`.

Dưới đây là một `Caddyfile` tối giản để phục vụ ứng dụng PHP:

```caddyfile
# Tên máy chủ (hostname) sẽ phản hồi
localhost

# Tùy chọn, thư mục gốc chứa tệp cần phục vụ; nếu bỏ qua sẽ dùng thư mục hiện tại
#root public/
php_server
```

Một tệp `Caddyfile` đầy đủ hơn, bật nhiều tính năng và cung cấp sẵn các biến môi trường tiện dụng được đính kèm [trong repository FrankenPHP](https://github.com/php/frankenphp/blob/main/caddy/frankenphp/Caddyfile)
cũng như trong các Docker image.

Bản thân PHP có thể được cấu hình [bằng tệp `php.ini`](https://www.php.net/manual/configuration.file.php).

Tùy theo phương pháp cài đặt, FrankenPHP và trình thông dịch PHP sẽ tìm tệp cấu hình tại các vị trí dưới đây.

## Docker

FrankenPHP:

- `/etc/frankenphp/Caddyfile`: tệp cấu hình chính
- `/etc/frankenphp/Caddyfile.d/*.caddyfile`: các tệp cấu hình bổ sung được tự động nạp

PHP:

- `php.ini`: `/usr/local/etc/php/php.ini` (không có sẵn tệp `php.ini` mặc định)
- các tệp cấu hình bổ sung: `/usr/local/etc/php/conf.d/*.ini`
- các PHP extension: `/usr/local/lib/php/extensions/no-debug-zts-<YYYYMMDD>/`
- Bạn nên sao chép một mẫu cấu hình chính thức do dự án PHP cung cấp:

```dockerfile
FROM dunglas/frankenphp

# Môi trường production:
RUN cp $PHP_INI_DIR/php.ini-production $PHP_INI_DIR/php.ini

# Hoặc môi trường phát triển:
RUN cp $PHP_INI_DIR/php.ini-development $PHP_INI_DIR/php.ini
```

## Gói RPM và Debian

FrankenPHP:

- `/etc/frankenphp/Caddyfile`: tệp cấu hình chính
- `/etc/frankenphp/Caddyfile.d/*.caddyfile`: các tệp cấu hình bổ sung được tự động nạp

PHP:

- `php.ini`: `/etc/php-zts/php.ini` (một tệp `php.ini` với thiết lập sẵn cho production được cung cấp mặc định)
- các tệp cấu hình bổ sung: `/etc/php-zts/conf.d/*.ini`

## Tệp nhị phân tĩnh (Static binary)

FrankenPHP:

- Trong thư mục làm việc hiện tại: `Caddyfile`

PHP:

- `php.ini`: Thư mục nơi chạy lệnh `frankenphp run` hoặc `frankenphp php-server`, sau đó là `/etc/frankenphp/php.ini`
- các tệp cấu hình bổ sung: `/etc/frankenphp/php.d/*.ini`
- các PHP extension: không thể nạp động, cần đóng gói trực tiếp vào tệp nhị phân
- sao chép một trong hai tệp `php.ini-production` hoặc `php.ini-development` có sẵn [trong mã nguồn PHP](https://github.com/php/php-src/).

## Cấu hình Caddyfile

Các [chỉ thị HTTP](https://caddyserver.com/docs/caddyfile/concepts#directives) `php_server` hoặc `php` có thể được sử dụng bên trong các khối site để phục vụ ứng dụng PHP của bạn.

Ví dụ tối giản:

```caddyfile
localhost {
	# Bật nén response (tùy chọn)
	encode zstd br gzip
	# Thực thi các tệp PHP trong thư mục hiện tại và phục vụ tệp tĩnh
	php_server
}
```

Bạn cũng có thể cấu hình FrankenPHP một cách tường minh thông qua [tùy chọn toàn cục](https://caddyserver.com/docs/caddyfile/concepts#global-options) `frankenphp`:

```caddyfile
{
	frankenphp {
		num_threads <num_threads> # Đặt số lượng PHP thread khởi chạy cho các request không do worker phục vụ; các worker thread được tính thêm riêng. Mặc định: phần còn lại của 2x số CPU khả dụng sau khi trừ đi số thread của worker, tối thiểu là 1.
		max_threads <num_threads> # Giới hạn tổng số PHP thread có thể chạy đồng thời, bao gồm cả worker. Mặc định: số thread khởi chạy lúc khởi động. Có thể đặt là 'auto'.
		max_wait_time <duration> # Đặt thời gian tối đa một request có thể chờ PHP thread rảnh trước khi quá hạn (timeout). Mặc định: tắt.
		max_idle_time <duration> # Đặt thời gian nhàn rỗi tối đa của một thread mở rộng tự động trước khi bị hủy kích hoạt. Mặc định: 5s.
		max_requests <num> # (thử nghiệm) Đặt số lượng request tối đa một PHP thread xử lý trước khi khởi động lại, hữu ích để giảm thiểu rò rỉ bộ nhớ. Áp dụng cho cả thread thường và worker thread. Mặc định: 0 (không giới hạn).
		php_ini <key> <value> # Đặt một chỉ thị php.ini. Có thể dùng nhiều lần để đặt nhiều chỉ thị.
		worker {
			file <path> # Đặt đường dẫn tới script worker.
			num <num> # Đặt số lượng PHP thread khởi chạy, mặc định là 2x số CPU khả dụng.
			env <key> <value> # Đặt thêm một biến môi trường với giá trị chỉ định. Có thể khai báo nhiều lần cho nhiều biến môi trường.
			watch <path> # Đặt đường dẫn cần theo dõi thay đổi tệp. Có thể khai báo nhiều lần cho nhiều đường dẫn.
			name <name> # Đặt tên của worker, dùng trong log và metrics. Mặc định: đường dẫn tuyệt đối của tệp worker
			max_consecutive_failures <num> # Đặt số lần lỗi liên tiếp tối đa trước khi worker bị coi là không khỏe mạnh; -1 nghĩa là worker luôn khởi động lại. Mặc định: 6.
		}
	}
}

# ...
```

Ngoài ra, bạn có thể dùng dạng rút gọn một dòng của tùy chọn `worker`:

```caddyfile
{
	frankenphp {
		worker <file> <num>
	}
}

# ...
```

Bạn cũng có thể khai báo nhiều worker nếu phục vụ nhiều ứng dụng trên cùng một máy chủ:

```caddyfile
app.example.com {
    root /path/to/app/public
	php_server {
		root /path/to/app/public # giúp bộ nhớ đệm hoạt động hiệu quả hơn
		worker index.php <num>
	}
}

other.example.com {
    root /path/to/other/public
	php_server {
		root /path/to/other/public
		worker index.php <num>
	}
}

# ...
```

Thông thường, chỉ thị `php_server` đã đáp ứng đủ nhu cầu của bạn,
nhưng nếu cần kiểm soát hoàn toàn, bạn có thể dùng chỉ thị cấp thấp hơn là `php`.
Chỉ thị `php` chuyển toàn bộ đầu vào cho PHP thay vì kiểm tra trước xem
đó có phải là tệp PHP hay không. Đọc thêm trong [trang tối ưu hóa hiệu năng](performance.md#try_files).
Một request có đường dẫn không chứa phần mở rộng nào thuộc `split_path` sẽ nhận về mã 404, trừ khi có worker xử lý nó.

Sử dụng chỉ thị `php_server` tương đương với cấu hình sau:

```caddyfile
route {
	# Thêm dấu gạch chéo cuối cho các request trỏ tới thư mục
	@canonicalPath {
		file {path}/index.php
		not path */
	}
	redir @canonicalPath ./{http.request.orig_uri.path.file_escaped}/{http.request.orig_uri.prefixed_query} 308
	# Nếu tệp được yêu cầu không tồn tại, thử các tệp index
	@indexFiles file {
		try_files {path} {path}/index.php index.php
		split_path .php
	}
	rewrite @indexFiles {http.matchers.file.relative}
	# FrankenPHP!
	@phpFiles path *.php
	php @phpFiles
	file_server
}
```

Hai chỉ thị `php_server` và `php` hỗ trợ các tùy chọn sau:

```caddyfile
php_server [<matcher>] {
	root <directory> # Đặt thư mục gốc cho site. Mặc định: lấy từ chỉ thị `root`.
	split_path <delim...> # Đặt các chuỗi con dùng để tách URI thành hai phần. Chuỗi con khớp đầu tiên nằm ở cuối một phân đoạn đường dẫn sẽ được dùng để tách "path info" khỏi đường dẫn. Phần đầu kèm chuỗi con khớp được coi là tên tài nguyên (script CGI) thực tế. Phần thứ hai được gán vào PATH_INFO để script sử dụng. Mặc định: `.php`
	resolve_root_symlink false # Tắt việc phân giải liên kết tượng trưng (symlink) của thư mục `root` sang đường dẫn thực tế nếu có (mặc định được bật).
	name <name> # Đặt tên cho máy chủ này, dùng để gắn nhãn worker, metrics và log. Mặc định: host matcher đầu tiên của route bao ngoài, hoặc địa chỉ lắng nghe đầu tiên.
	env <key> <value> # Đặt thêm một biến môi trường với giá trị chỉ định. Có thể khai báo nhiều lần cho nhiều biến môi trường.
	file_server off # Tắt chỉ thị file_server tích hợp sẵn.
	file_server { # Cấu hình chỉ thị file_server tích hợp sẵn. Chấp nhận mọi tùy chọn của file_server trừ root, ví dụ `precompressed zstd br gzip`.
		<options...>
	}
	request_body_timeout <duration> # Đặt thời gian chờ nhàn rỗi khi đọc nội dung (body) request: ngắt kết nối client bị treo (slow POST) với mã 408 và không chạy script trên phần body chưa đầy đủ, trong khi các lượt tải lên ổn định với mọi kích thước vẫn thành công. Mặc định: 60s. Đặt 0 để tắt.
	worker { # Tạo một worker riêng cho máy chủ này. Có thể khai báo nhiều lần cho nhiều worker.
		file <path> # Đặt đường dẫn tới script worker, có thể tương đối theo thư mục gốc của php_server
		num <num> # Đặt số lượng PHP thread khởi chạy, mặc định là 2x số CPU khả dụng
		name <name> # Đặt tên cho worker, dùng trong log và metrics. Mặc định: đường dẫn tuyệt đối của tệp worker. Tự thêm hậu tố số nếu tên đã được sử dụng.
		watch <path> # Đặt đường dẫn cần theo dõi thay đổi tệp. Có thể khai báo nhiều lần cho nhiều đường dẫn.
		env <key> <value> # Đặt thêm một biến môi trường với giá trị chỉ định. Có thể khai báo nhiều lần cho nhiều biến môi trường. Biến môi trường của worker cũng được kế thừa từ php_server cha nhưng có thể ghi đè tại đây.
		match <path> # Khớp worker với một mẫu đường dẫn. Ghi đè try_files và chỉ dùng được trong chỉ thị php_server.
	}
	worker <other_file> <num> # Cũng có thể dùng dạng rút gọn như trong khối frankenphp toàn cục.
}
```

### Theo dõi thay đổi tệp

Vì worker chỉ khởi động ứng dụng một lần và giữ trong bộ nhớ, nên mọi thay đổi
đối với tệp PHP của bạn sẽ không có hiệu lực ngay lập tức.

Thay vào đó, bạn có thể cấu hình tự động khởi động lại worker khi tệp thay đổi thông qua chỉ thị `watch`.
Tính năng này rất hữu ích cho môi trường phát triển.

```caddyfile
{
	frankenphp {
		worker {
			file  /path/to/app/public/worker.php
			watch
		}
	}
}
```

Tính năng này thường được dùng kết hợp với [hot reload](hot-reload.md).

Nếu không chỉ định thư mục cho `watch`, hệ thống sẽ dùng giá trị mặc định `./**/*.{env,php,twig,yaml,yml}`,
theo dõi toàn bộ tệp `.env`, `.php`, `.twig`, `.yaml` và `.yml` trong thư mục hiện tại và các thư mục con
nơi tiến trình FrankenPHP được khởi chạy. Bạn cũng có thể chỉ định một hoặc nhiều thư mục bằng
[mẫu tên tệp kiểu shell](https://pkg.go.dev/path/filepath#Match):

```caddyfile
{
	frankenphp {
		worker {
			file  /path/to/app/public/worker.php
			watch /path/to/app # theo dõi mọi tệp trong tất cả thư mục con của /path/to/app
			watch /path/to/app/*.php # theo dõi các tệp có đuôi .php trong /path/to/app
			watch /path/to/app/**/*.php # theo dõi các tệp PHP trong /path/to/app và các thư mục con
			watch /path/to/app/**/*.{php,twig} # theo dõi các tệp PHP và Twig trong /path/to/app và các thư mục con
		}
	}
}
```

- Mẫu `**` biểu thị việc theo dõi đệ quy
- Các đường dẫn thư mục cũng có thể là đường dẫn tương đối (tính từ nơi khởi chạy tiến trình FrankenPHP)
- Nếu bạn khai báo nhiều worker, tất cả sẽ cùng được khởi động lại khi có tệp thay đổi
- Cẩn trọng khi theo dõi các tệp được tạo ra lúc chạy (như tệp log) vì chúng có thể khiến worker khởi động lại liên tục ngoài ý muốn.

Trình theo dõi tệp dựa trên [e-dant/watcher](https://github.com/e-dant/watcher).

## Khớp worker với đường dẫn

Trong các ứng dụng PHP truyền thống, các script luôn được đặt trong thư mục public.
Điều này cũng áp dụng với các script worker, vốn được xử lý như mọi script PHP khác.
Nếu bạn muốn đặt script worker bên ngoài thư mục public, bạn có thể dùng chỉ thị `match`.

Chỉ thị `match` là một giải pháp thay thế tối ưu hơn cho `try_files`, chỉ khả dụng bên trong `php_server` và `php`.
Ví dụ sau sẽ luôn phục vụ tệp trong thư mục public nếu tệp đó tồn tại,
ngược lại sẽ chuyển tiếp request tới worker khớp với mẫu đường dẫn.

```caddyfile
php_server {
	worker {
		file /path/to/worker.php # tệp có thể nằm ngoài thư mục public
		match /api/* # mọi request bắt đầu bằng /api/ sẽ do worker này xử lý
	}
}
```

Khi `match` định tuyến một request tới worker, `PATH_INFO` và `DOCUMENT_URI` luôn rỗng. `SCRIPT_NAME` và `PHP_SELF` là tên của script worker nếu script nằm trong document root, ngược lại sẽ rỗng.

## Khởi động lại thread sau một số lượng request (thử nghiệm)

FrankenPHP có thể tự động khởi động lại các PHP thread sau khi chúng xử lý một số lượng request nhất định.
Khi một thread đạt đến giới hạn, nó sẽ được khởi động lại hoàn toàn,
giải phóng toàn bộ bộ nhớ và trạng thái. Các thread khác vẫn tiếp tục phục vụ request trong lúc quá trình này diễn ra.

Nếu bạn nhận thấy bộ nhớ tăng dần theo thời gian, giải pháp lý tưởng nhất là báo cáo lỗi rò rỉ bộ nhớ
cho người duy trì extension hoặc thư viện gây ra lỗi.
Tuy nhiên, khi việc sửa lỗi phụ thuộc vào bên thứ ba ngoài tầm kiểm soát của bạn,
`max_requests` cung cấp một biện pháp khắc phục thực tế và tạm thời cho môi trường production:

```caddyfile
{
	frankenphp {
		max_requests 500
	}
}
```

## Biến môi trường

Bạn có thể sử dụng các biến môi trường sau để chèn chỉ thị Caddy vào `Caddyfile` mà không cần sửa trực tiếp tệp:

- `SERVER_NAME`: thay đổi [các địa chỉ lắng nghe](https://caddyserver.com/docs/caddyfile/concepts#addresses); các tên máy chủ được cung cấp cũng sẽ được dùng để tạo chứng chỉ TLS
- `SERVER_ROOT`: thay đổi thư mục gốc của site, mặc định là `public/`
- `CADDY_GLOBAL_OPTIONS`: chèn [các tùy chọn toàn cục](https://caddyserver.com/docs/caddyfile/options)
- `FRANKENPHP_CONFIG`: chèn cấu hình vào bên trong chỉ thị `frankenphp`

Giống như FPM và CLI SAPI, các biến môi trường được cung cấp mặc định trong biến siêu toàn cục `$_SERVER`.

Giá trị `S` của [chỉ thị PHP `variables_order`](https://www.php.net/manual/ini.core.php#ini.variables-order) luôn tương đương với `ES` bất kể vị trí của `E` trong chỉ thị này.

## Cấu hình PHP

Để nạp [các tệp cấu hình PHP bổ sung](https://www.php.net/manual/configuration.file.php#configuration.file.scan),
bạn có thể sử dụng biến môi trường `PHP_INI_SCAN_DIR`.
Khi được thiết lập, PHP sẽ nạp tất cả các tệp có phần mở rộng `.ini` trong các thư mục được chỉ định.

Bạn cũng có thể thay đổi cấu hình PHP bằng chỉ thị `php_ini` trong `Caddyfile`:

```caddyfile
{
    frankenphp {
        php_ini memory_limit 256M

        # hoặc

        php_ini {
            memory_limit 256M
            max_execution_time 15
        }
    }
}
```

### Tắt HTTPS

Mặc định, FrankenPHP sẽ tự động bật HTTPS cho tất cả các tên máy chủ, bao gồm cả `localhost`.
Nếu bạn muốn tắt HTTPS (ví dụ trong môi trường phát triển), hãy đặt biến môi trường `SERVER_NAME` thành `http://` hoặc `:80`.

Ngoài ra, bạn có thể áp dụng các phương pháp khác được mô tả trong [tài liệu Caddy](https://caddyserver.com/docs/automatic-https#activation).

Nếu bạn muốn dùng HTTPS với địa chỉ IP `127.0.0.1` thay vì tên máy chủ `localhost`, vui lòng xem mục [các vấn đề đã biết](known-issues.md#sử-dụng-https127001-với-docker).

### Song công toàn phần — Full duplex (HTTP/1)

Khi sử dụng HTTP/1.x, đôi khi bạn cần bật chế độ song công toàn phần (full-duplex) để cho phép ghi response trước khi toàn bộ body
được đọc xong (ví dụ: [Mercure](mercure.md), WebSocket, Server-Sent Events, v.v.).

Đây là cấu hình tùy chọn (opt-in) cần được thêm vào phần tùy chọn toàn cục trong `Caddyfile`:

```caddyfile
{
  servers {
    enable_full_duplex
  }
}
```

> [!CAUTION]
>
> Bật tùy chọn này có thể khiến các HTTP/1.x client cũ không hỗ trợ full-duplex bị treo (deadlock).

Tùy chọn này cũng có thể được cấu hình thông qua biến môi trường `CADDY_GLOBAL_OPTIONS`:

```sh
CADDY_GLOBAL_OPTIONS="servers {
  enable_full_duplex
}"
```

Bạn có thể xem thêm thông tin về thiết lập này trong [tài liệu Caddy](https://caddyserver.com/docs/caddyfile/options#enable-full-duplex).

### Giới hạn kích thước body của request

Để giới hạn kích thước phần thân (body) của request, hãy sử dụng chỉ thị [`request_body`](https://caddyserver.com/docs/caddyfile/directives/request_body):

```caddyfile
request_body {
	max_size 10MB
}
```

Các request có kích thước body lớn hơn sẽ nhận về response `413 Request Entity Too Large`.
Nếu PHP đọc body trước khi script chạy (các request `POST` có `Content-Type` như form và tải tệp lên), script sẽ không được thực thi.
Nếu script tự đọc body thông qua `php://input` hoặc `request_parse_body()`, thao tác đọc sẽ ném ngoại lệ `FrankenPHP\RequestBodyTooLargeException` ngay khi vượt giới hạn, đảm bảo một body bị cắt cụt không bao giờ bị nhầm là body hoàn chỉnh.

### Body của request không đầy đủ

Nếu không thể đọc toàn bộ body (client đóng kết nối trước khi gửi hết body, body kết thúc trước khi đạt `Content-Length` đã khai báo, body dạng chunked không được kết thúc, stream HTTP/2 hoặc HTTP/3 bị reset, hoặc `request_body_timeout` hết hạn), FrankenPHP từ chối request với response `400 Bad Request`, hoặc `408 Request Timeout` nếu quá thời gian chờ.
Nếu PHP đọc body trước khi script chạy, script sẽ không được thực thi.
Nếu script tự đọc body thông qua `php://input` hoặc `request_parse_body()`, thao tác đọc sẽ ném ngoại lệ `FrankenPHP\RequestBodyIncompleteException`, đảm bảo một body bị cắt cụt không bao giờ bị nhầm là body hoàn chỉnh. Nếu chưa có header nào được gửi, response 400 hoặc 408 sẽ thay thế đầu ra của script.
`FrankenPHP\RequestBodyIncompleteException` và `FrankenPHP\RequestBodyTooLargeException` đều kế thừa `FrankenPHP\RequestBodyException`, nên chỉ cần một `catch` là xử lý được cả hai. Sau khi một trong hai ngoại lệ này xảy ra, `php://input` trả về chuỗi rỗng.

## Bật chế độ gỡ lỗi (debug)

Khi sử dụng Docker image, hãy đặt biến môi trường `CADDY_GLOBAL_OPTIONS` thành `debug` để bật chế độ gỡ lỗi:

```console
docker run -v $PWD:/app/public \
    -e CADDY_GLOBAL_OPTIONS=debug \
    -p 80:80 -p 443:443 -p 443:443/udp \
    dunglas/frankenphp
```

## Tự động hoàn thành lệnh trên shell (Shell completion)

FrankenPHP tích hợp sẵn hỗ trợ tự động hoàn thành lệnh (shell completion) cho Bash, Zsh, Fish và PowerShell. Tính năng này hỗ trợ gợi ý cho tất cả các lệnh (bao gồm cả các lệnh tùy chỉnh như `php-server`, `php-cli` và `extension-init`) cùng các cờ tham số của chúng.

### Bash

Để nạp shell completion trong phiên shell hiện tại:

```console
source <(frankenphp completion bash)
```

Để tự động nạp cho mọi phiên mới, chạy:

**Linux:**

```console
frankenphp completion bash > /usr/share/bash-completion/completions/frankenphp
```

**macOS:**

```console
frankenphp completion bash > $(brew --prefix)/share/bash-completion/completions/frankenphp
```

### Zsh

Nếu môi trường của bạn chưa bật shell completion, bạn cần kích hoạt trước bằng cách chạy lệnh sau một lần:

```console
echo "autoload -U compinit; compinit" >> ~/.zshrc
```

Để nạp shell completion cho mọi phiên làm việc, chạy một lần:

```console
frankenphp completion zsh > "${fpath[1]}/_frankenphp"
```

Bạn sẽ cần mở một phiên shell mới để thiết lập có hiệu lực.

### Fish

Để nạp shell completion trong phiên shell hiện tại:

```console
frankenphp completion fish | source
```

Để nạp cho mọi phiên mới, chạy một lần:

```console
frankenphp completion fish > ~/.config/fish/completions/frankenphp.fish
```

### PowerShell

Để nạp shell completion trong phiên shell hiện tại:

```powershell
frankenphp completion powershell | Out-String | Invoke-Expression
```

Để nạp cho mọi phiên mới, chạy một lần:

```powershell
frankenphp completion powershell | Out-File -FilePath (Join-Path (Split-Path $PROFILE) "frankenphp.ps1")
Add-Content -Path $PROFILE -Value '. (Join-Path (Split-Path $PROFILE) "frankenphp.ps1")'
```

Bạn sẽ cần mở một phiên shell mới để thiết lập có hiệu lực.
