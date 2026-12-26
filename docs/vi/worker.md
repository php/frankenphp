---
title: "Chế độ worker của FrankenPHP: giữ ứng dụng PHP trong bộ nhớ"
description: Chạy FrankenPHP ở chế độ worker để giữ ứng dụng PHP luôn khởi tạo sẵn giữa các request, loại bỏ chi phí bootstrap và phản hồi chỉ trong vài mili giây.
---

# Sử dụng worker của FrankenPHP

Khởi động ứng dụng của bạn một lần duy nhất và giữ sẵn trong bộ nhớ.
FrankenPHP sẽ xử lý các request đến chỉ trong vài mili giây.

## Khởi chạy script worker của FrankenPHP

### Chạy worker của FrankenPHP với Docker

Đặt giá trị biến môi trường `FRANKENPHP_CONFIG` thành `worker /path/to/your/worker/script.php`:

```bash
docker run \
    -e FRANKENPHP_CONFIG="worker /app/path/to/your/worker/script.php" \
    -v $PWD:/app \
    -p 80:80 -p 443:443 -p 443:443/udp \
    dunglas/frankenphp
```

### Chạy worker của FrankenPHP với tệp nhị phân độc lập

Sử dụng tùy chọn `--worker` của lệnh `php-server` để phục vụ nội dung trong thư mục hiện tại bằng worker:

```bash
frankenphp php-server --worker /path/to/your/worker/script.php
```

Nếu ứng dụng PHP của bạn được [nhúng vào tệp nhị phân](embed.md), bạn có thể thêm một tệp `Caddyfile` tùy chỉnh vào thư mục gốc của ứng dụng.
Tệp này sẽ được sử dụng tự động.

Bạn cũng có thể [tự động khởi động lại worker khi tệp thay đổi](config.md#theo-dõi-thay-đổi-tệp) bằng tùy chọn `--watch`.
Lệnh sau sẽ kích hoạt khởi động lại bất cứ khi nào có tệp đuôi `.php` trong thư mục `/path/to/your/app/` hoặc các thư mục con bị chỉnh sửa:

```bash
frankenphp php-server --worker /path/to/your/worker/script.php --watch="/path/to/your/app/**/*.php"
```

Tính năng này thường được dùng kết hợp với [hot reload](hot-reload.md).

## Chế độ worker cho Symfony

Xem [tài liệu chế độ worker của Symfony với FrankenPHP](symfony.md#chế-độ-worker-của-symfony-với-frankenphp).

## Chế độ worker cho Laravel Octane

Xem [tài liệu Laravel Octane với FrankenPHP](laravel.md#laravel-octane).

## Viết script worker FrankenPHP tùy chỉnh

Ví dụ sau minh họa cách tự viết script worker mà không cần phụ thuộc vào thư viện bên thứ ba:

```php
<?php
// public/index.php

// Khởi động ứng dụng của bạn
require __DIR__.'/vendor/autoload.php';

$myApp = new \App\Kernel();
$myApp->boot();

// Khai báo handler bên ngoài vòng lặp để tối ưu hiệu năng (giảm việc lặp lại)
$handler = static function () use ($myApp) {
    try {
        // Được gọi mỗi khi có request đến,
        // các biến siêu toàn cục, php://input và các trạng thái tương tự đều được đặt lại
        echo $myApp->handle($_GET, $_POST, $_COOKIE, $_FILES, $_SERVER);
    } catch (\Throwable $exception) {
        // `set_exception_handler` chỉ được gọi khi script worker kết thúc,
        // điều này có thể không như bạn mong đợi, vì vậy hãy bắt và xử lý ngoại lệ tại đây
        (new \MyCustomExceptionHandler)->handleException($exception);
    }
};

$maxRequests = (int)($_SERVER['MAX_REQUESTS'] ?? 0);
for ($nbRequests = 0; !$maxRequests || $nbRequests < $maxRequests; ++$nbRequests) {
    $keepRunning = \frankenphp_handle_request($handler);

    // Thực hiện tác vụ sau khi đã gửi HTTP response
    $myApp->terminate();

    // Gọi bộ thu gom rác (GC) để giảm khả năng nó bị kích hoạt giữa chừng lúc đang tạo trang
    gc_collect_cycles();

    if (!$keepRunning) break;
}

// Dọn dẹp tài nguyên
$myApp->shutdown();
```

Sau đó, khởi chạy ứng dụng và dùng biến môi trường `FRANKENPHP_CONFIG` để cấu hình worker:

```bash
docker run \
    -e FRANKENPHP_CONFIG="worker ./public/index.php" \
    -v $PWD:/app \
    -p 80:80 -p 443:443 -p 443:443/udp \
    dunglas/frankenphp
```

Mặc định, 2 worker trên mỗi CPU sẽ được khởi chạy.
Bạn cũng có thể chỉ định số lượng worker muốn khởi chạy:

```bash
docker run \
    -e FRANKENPHP_CONFIG="worker ./public/index.php 42" \
    -v $PWD:/app \
    -p 80:80 -p 443:443 -p 443:443/udp \
    dunglas/frankenphp
```

### Sử dụng PSR-15

Nếu ứng dụng của bạn dùng chuẩn [PSR-15](https://www.php-fig.org/psr/psr-15/) thay vì biến siêu toàn cục, hãy chuyển đổi request/response ở biên của handler bằng [`nyholm/psr7`](https://github.com/Nyholm/psr7) và [`nyholm/psr7-server`](https://github.com/Nyholm/psr7-server):

```console
composer require nyholm/psr7 nyholm/psr7-server psr/http-server-handler
```

```php
<?php
// public/index.php

require __DIR__.'/vendor/autoload.php';

use Nyholm\Psr7\Factory\Psr17Factory;
use Nyholm\Psr7Server\ServerRequestCreator;

$myApp = new \App\Kernel(); // triển khai Psr\Http\Server\RequestHandlerInterface
$myApp->boot();

$psr17Factory = new Psr17Factory();
$creator = new ServerRequestCreator(
    $psr17Factory, // ServerRequestFactory
    $psr17Factory, // UriFactory
    $psr17Factory, // UploadedFileFactory
    $psr17Factory, // StreamFactory
);

$handler = static function () use ($myApp, $creator) {
    $response = $myApp->handle($creator->fromGlobals());

    http_response_code($response->getStatusCode());
    foreach ($response->getHeaders() as $name => $values) {
        foreach ($values as $value) {
            header("$name: $value", false);
        }
    }
    echo $response->getBody();
};

$maxRequests = (int)($_SERVER['MAX_REQUESTS'] ?? 0);
for ($nbRequests = 0; !$maxRequests || $nbRequests < $maxRequests; ++$nbRequests) {
    $keepRunning = \frankenphp_handle_request($handler);
    gc_collect_cycles();
    if (!$keepRunning) break;
}
```

### Khởi động lại worker sau một số lượng request nhất định

Do ban đầu PHP không được thiết kế cho các tiến trình chạy dài hạn, nhiều thư viện và mã nguồn cũ vẫn có thể bị rò rỉ bộ nhớ.
Một giải pháp khắc phục để chạy loại mã này trong chế độ worker là khởi động lại script worker sau khi đã xử lý một số lượng request nhất định:

Đoạn mã worker ở trên cho phép cấu hình số request tối đa cần xử lý thông qua biến môi trường `MAX_REQUESTS`.

### Khởi động lại worker thủ công

Ngoài khả năng khởi động lại worker [khi tệp thay đổi](config.md#theo-dõi-thay-đổi-tệp), bạn cũng có thể khởi động lại toàn bộ worker
một cách êm ái thông qua [Caddy admin API](https://caddyserver.com/docs/api). Nếu admin API đã được bật trong
[Caddyfile](config.md#cấu-hình-caddyfile), bạn chỉ cần gửi một request POST đơn giản tới endpoint khởi động lại như sau:

```bash
curl -X POST http://localhost:2019/frankenphp/workers/restart
```

### Xử lý sự cố worker

Nếu script worker bị sập với mã thoát khác 0, FrankenPHP sẽ khởi động lại nó theo chiến lược lùi thời gian theo cấp số nhân (exponential backoff).
Nếu script worker duy trì hoạt động lâu hơn 2 lần khoảng thời gian backoff gần nhất,
nó sẽ không bị tính phạt và sẽ được khởi động lại bình thường.
Tuy nhiên, nếu script worker liên tục thất bại với mã thoát khác 0 trong một khoảng thời gian ngắn
(ví dụ do lỗi cú pháp trong script), FrankenPHP sẽ dừng hẳn với thông báo lỗi: `too many consecutive failures`.

Số lần thất bại liên tiếp tối đa có thể được cấu hình trong [Caddyfile](config.md#cấu-hình-caddyfile) bằng tùy chọn `max_consecutive_failures`:

```caddyfile
frankenphp {
    worker {
        # ...
        max_consecutive_failures 10
    }
}
```

### Số lượng thread

Các worker thread được cấp phát bổ sung trên `num_threads` (vốn đếm số thread dành cho các request không có worker phục vụ), còn `max_threads` giới hạn tổng số thread của toàn bộ tiến trình bao gồm cả worker.

Khi không được thiết lập, `num_threads` mặc định bằng phần còn lại của 2x số CPU khả dụng sau khi đã trừ đi số thread của các worker, tối thiểu là 1: một worker với giá trị `num` mặc định sẽ luôn để lại ít nhất 1 thread cho các request khác.

## Hành vi của biến siêu toàn cục (Superglobals)

Các [biến siêu toàn cục của PHP](https://www.php.net/manual/language.variables.superglobals.php) (`$_SERVER`, `$_ENV`, `$_GET`...)
hoạt động như sau:

- trước lần gọi `frankenphp_handle_request()` đầu tiên, biến siêu toàn cục chứa các giá trị gắn với chính script worker
- trong và sau khi gọi `frankenphp_handle_request()`, biến siêu toàn cục chứa các giá trị phát sinh từ HTTP request đang xử lý; mỗi lần gọi `frankenphp_handle_request()` sẽ cập nhật lại các giá trị này

Để truy cập giá trị biến siêu toàn cục của script worker bên trong callback, bạn phải sao chép chúng và đưa bản sao vào phạm vi của callback:

```php
<?php
// Sao chép biến siêu toàn cục $_SERVER của worker trước lần gọi frankenphp_handle_request() đầu tiên
$workerServer = $_SERVER;

$handler = static function () use ($workerServer) {
    var_dump($_SERVER); // $_SERVER gắn với request hiện tại
    var_dump($workerServer); // $_SERVER của script worker
};

// ...
```

Hầu hết các biến siêu toàn cục (`$_GET`, `$_POST`, `$_COOKIE`, `$_FILES`, `$_SERVER`, `$_REQUEST`) đều được tự động đặt lại giữa các request.
Tuy nhiên, **`$_ENV` hiện không được đặt lại giữa các request**.
Điều này có nghĩa là mọi thay đổi đối với `$_ENV` trong một request sẽ tiếp tục tồn tại và hiển thị cho các request tiếp theo được xử lý trên cùng worker thread đó.
Tránh lưu trữ dữ liệu nhạy cảm hoặc dữ liệu riêng của từng request vào `$_ENV`.

## Trạng thái tồn tại giữa các request

Vì chế độ worker giữ tiến trình PHP sống xuyên suốt giữa các request, FrankenPHP chỉ đặt lại các trạng thái gắn liền với HTTP request đang xử lý: các biến siêu toàn cục (ngoại trừ `$_ENV`), body của request, response header, đầu ra và phiên làm việc (session).
Mọi thứ khác đều được dùng chung giữa các request chạy trên cùng một thread, tương tự một script CLI chạy dài hạn, bao gồm:

- **Biến tĩnh (`static`)**: Các biến khai báo với từ khóa `static` bên trong hàm hoặc phương thức sẽ giữ nguyên giá trị giữa các request.
- **Thuộc tính tĩnh của lớp**: Các thuộc tính `static` trên class sẽ tồn tại xuyên suốt giữa các request.
- **Biến toàn cục**: Các biến thuộc phạm vi toàn cục của script worker sẽ tồn tại giữa các request.
- **Bộ nhớ đệm trong RAM**: Mọi dữ liệu lưu trong bộ nhớ (mảng, đối tượng) bên ngoài request handler sẽ được giữ lại.
- **Thiết lập runtime của engine**: Các thay đổi thực hiện qua `ini_set()`, `stream_context_set_default()`, `date_default_timezone_set()`, `chdir()`, `stream_wrapper_register()`, `set_error_handler()` hoặc `set_exception_handler()` sẽ tiếp tục có hiệu lực với các request sau. Không bao giờ lưu giá trị riêng theo request hoặc người dùng tại đây, chẳng hạn thông tin xác thực trong stream context mặc định: thay vào đó hãy truyền context tường minh cho từng lời gọi. Điều này bao gồm cả `set_time_limit()`, vốn thay đổi `max_execution_time`: sau khi một request gọi `set_time_limit(0)`, các request sau trên cùng thread đó sẽ không bị giới hạn thời gian.
- **Trạng thái của engine và extension**: `error_get_last()`, `libxml_get_errors()` và `libxml_get_last_error()` trả về các lỗi còn sót lại từ request trước đó. `http_get_last_response_headers()` trả về response header của lệnh gọi HTTP gần nhất trên thread đó, kể cả từ request trước. `strtok()` tiếp tục chuỗi mà request trước đã truyền vào. `mt_rand()`, `rand()`, `shuffle()`, `str_shuffle()` và `array_rand()` dùng chung một bộ sinh số, được đặt hạt giống (seed) ở lần sử dụng đầu tiên hoặc bởi `mt_srand()` hay `srand()` và không được đặt lại seed giữa các request: các request sau sẽ tiếp tục dãy số của nó. `lcg_value()` cũng dùng một bộ sinh số chỉ được đặt seed một lần cho mỗi thread, và mã PHP không thể đặt lại seed này. Các lỗi, header và chuỗi này có thể chứa dữ liệu của client khác, và các giá trị ngẫu nhiên mà một client nhìn thấy có thể giúp client đó dự đoán những giá trị được sinh ra sau này cho các client khác trên cùng thread: hãy đặt lại chúng như hướng dẫn bên dưới.
- **Đối tượng trong vòng tham chiếu (reference cycle)**: Bộ thu gom rác (GC) chỉ hủy chúng khi PHP kích hoạt GC, có thể xảy ra ngay trong lúc đang xử lý một request sau đó, khiến hàm hủy (`__destruct`) chạy trong request kia và đẩy đầu ra về phía client đó. Hãy gọi `gc_collect_cycles()` ngay sau khi `frankenphp_handle_request()` trả về, giống như ví dụ ở trên.
- **Các hàm shutdown**: Các callback đăng ký bằng `register_shutdown_function()` chỉ chạy khi script worker dừng lại, không phải lúc kết thúc request đã đăng ký chúng, và sẽ nằm trong bộ nhớ cho đến lúc đó. Nếu một request làm dừng script (`exit()`, lỗi nghiêm trọng hoặc quá hạn timeout), chúng sẽ chạy trong request đó và đầu ra cùng header sẽ gửi về client tương ứng. Hãy đăng ký chúng một lần duy nhất bên ngoài handler, còn các tác vụ theo từng request thì chạy ở cuối handler hoặc sau khi `frankenphp_handle_request()` trả về.
- **Thiết lập cấp tiến trình**: `umask()` và `setlocale()` tác động lên toàn bộ tiến trình FrankenPHP chứ không chỉ thread hiện tại. Chế độ worker không khôi phục chúng giữa các request, và ở mọi chế độ chúng cũng ảnh hưởng tới các request đang chạy song song. Hãy thiết lập chúng một lần duy nhất lúc khởi động, hoặc gọi `chmod()` trên tệp mới tạo thay vì thay đổi umask.

Đây là hành vi có chủ đích và chính là yếu tố giúp chế độ worker đạt tốc độ vượt trội. Tuy nhiên, bạn cần lưu ý để tránh các tác dụng phụ ngoài ý muốn:

```php
<?php
function getCounter(): int {
    static $count = 0;
    return ++$count; // Tăng dần xuyên suốt các request!
}

$handler = static function () {
    echo getCounter(); // 1, 2, 3, ... cho từng request trên thread này
};

while (\frankenphp_handle_request($handler)) {
    // ...
}
```

Khi viết script worker, hãy đảm bảo đặt lại mọi trạng thái riêng theo từng request giữa các lần xử lý.
PHP cung cấp sẵn các hàm để đặt lại trạng thái của engine và extension nêu trên:

```php
<?php
$handler = static function () {
    // ...
};
$timeLimit = (int) ini_get('max_execution_time');

while (\frankenphp_handle_request($handler)) {
    set_time_limit($timeLimit);
    error_clear_last();
    libxml_clear_errors(); // yêu cầu có extension libxml
    http_clear_last_response_headers(); // PHP 8.4+
    mt_srand(); // đặt lại seed ngẫu nhiên, giống như khi không dùng chế độ worker
}
```

Hãy truyền chuỗi cần tách ngay ở lần gọi `strtok()` đầu tiên trong mỗi request thay vì phụ thuộc vào lần gọi trước đó.
Ưu tiên dùng một thực thể `Random\Randomizer` với engine riêng thay vì đặt seed cho bộ sinh số ngẫu nhiên toàn cục.
Hãy tạo các giá trị nhạy cảm về bảo mật, chẳng hạn token và mật khẩu, bằng `random_int()`, `random_bytes()` hoặc `Random\Randomizer` (engine mặc định của nó an toàn về mặt mật mã), không bao giờ dùng `mt_rand()`, `rand()` hay `lcg_value()`.

Các framework như [Symfony](symfony.md) và [Laravel Octane](laravel.md) đã tự động đặt lại phần lớn trạng thái cho bạn, nhưng bạn vẫn có thể cần tự reset các service riêng của mình. Với Symfony, các service có lưu trạng thái theo request nên triển khai [`Symfony\Contracts\Service\ResetInterface`](https://github.com/symfony/contracts/blob/main/Service/ResetInterface.php) để kernel tự động đặt lại giữa các request.
