---
title: Cập nhật thời gian thực với Mercure hub của FrankenPHP
description: FrankenPHP tích hợp sẵn Mercure hub để đẩy các sự kiện thời gian thực tới trình duyệt qua HTTP, mang đến giải pháp thay thế đơn giản hơn cho WebSocket.
---

# Thời gian thực (Real-time)

FrankenPHP đi kèm sẵn một [Mercure](https://mercure.rocks) hub tích hợp!
Mercure cho phép bạn đẩy các sự kiện thời gian thực tới toàn bộ thiết bị đang kết nối: chúng sẽ nhận được ngay lập tức một sự kiện JavaScript.

Đây là giải pháp thay thế tiện lợi cho WebSocket, dễ sử dụng và được hỗ trợ gốc bởi mọi trình duyệt web hiện đại!

![Mercure](../mercure-hub.png)

## Bật Mercure

Hỗ trợ Mercure mặc định đang tắt.
Dưới đây là một ví dụ `Caddyfile` tối giản bật cả FrankenPHP lẫn Mercure hub:

```caddyfile
# Tên máy chủ (hostname) sẽ phản hồi
localhost

mercure {
    # Đơn vị phát hành (issuer) của access token và các khóa xác minh chúng
    issuer https://localhost {
        publisher {
            jwt !ChangeThisMercureHubJWTSecretKey!
        }
        subscriber {
            jwt !ChangeThisMercureHubJWTSecretKey!
        }
    }
    # Cho phép subscriber ẩn danh (không cần access token)
    anonymous
}

root public/
php_server
```

Access token phải mang định danh của `issuer` đã ký nó trong claim `iss`.
`mercure_publish()` không cần bất kỳ token nào: nó xuất bản trực tiếp ngay bên trong tiến trình.
Khối `publisher` kích hoạt endpoint POST của hub, cần thiết để xuất bản từ bên ngoài máy chủ, chẳng hạn từ [các lệnh CLI](#xuất-bản-từ-lệnh-cli).
Nếu không có khối này, hub chỉ tiếp nhận các bản cập nhật từ `mercure_publish()`.

> [!TIP]
>
> Tệp [`Caddyfile` mẫu](https://github.com/php/frankenphp/blob/main/caddy/frankenphp/Caddyfile)
> đi kèm trong [các Docker image](docker.md) đã có sẵn phần cấu hình Mercure được chú thích kèm
> các biến môi trường tiện lợi để tùy chỉnh.
>
> Chỉ cần bỏ chú thích mục Mercure trong `/etc/frankenphp/Caddyfile` để kích hoạt.

Nếu bạn bật nén với chỉ thị `encode`, hãy loại trừ hub ra khỏi phạm vi nén:
các luồng SSE bị nén sẽ tiêu tốn bộ nhớ trên từng subscriber và dễ dẫn tới các cuộc tấn công kiểu BREACH.

```caddyfile
@compressible not path /.well-known/mercure
encode @compressible zstd br gzip
```

### Với `php-server`

Lệnh `frankenphp php-server --mercure` khởi chạy hub mà không cần `Caddyfile`, được cấu hình qua các biến môi trường:

- `MERCURE_PUBLISHER_JWT_KEY` và `MERCURE_SUBSCRIBER_JWT_KEY` (bắt buộc): các khóa dùng để xác minh token của publisher và subscriber
- `MERCURE_PUBLISHER_JWT_ALG` và `MERCURE_SUBSCRIBER_JWT_ALG` (mặc định: `HS256`): thuật toán ký các token này
- `MERCURE_TRUSTED_ISSUERS` (mặc định: `https://localhost`): các định danh được chấp nhận trong claim `iss` của token, phân tách bằng dấu phẩy hoặc khoảng trắng (`Caddyfile` mẫu đọc một định danh duy nhất từ biến này)
- `MERCURE_RESOURCE_IDENTIFIER` (mặc định: URL của hub mà client đã kết nối tới): giá trị mà claim `aud` của token bắt buộc phải chứa; hãy thiết lập biến này khi `--domain` để trống vì khi đó site sẽ phản hồi mọi `Host`

Các token phải tuân theo [định dạng mô tả bên dưới](#sử-dụng-file_get_contents): những token cấp cho hub 0.x sẽ bị từ chối.

## Đăng ký nhận cập nhật (Subscribing)

Mặc định, Mercure hub khả dụng tại đường dẫn `/.well-known/mercure` trên máy chủ FrankenPHP của bạn.
Để đăng ký nhận cập nhật, sử dụng lớp JavaScript gốc [`EventSource`](https://developer.mozilla.org/docs/Web/API/EventSource):

```html
<!-- public/index.html -->
<!doctype html>
<title>Mercure Example</title>
<script>
  const eventSource = new EventSource("/.well-known/mercure?match=my-topic");
  eventSource.onmessage = function (event) {
    console.log("New message:", event.data);
  };
</script>
```

## Xuất bản cập nhật (Publishing)

### Sử dụng `mercure_publish()`

FrankenPHP cung cấp hàm tiện ích `mercure_publish()` để xuất bản cập nhật tới Mercure hub tích hợp sẵn:

```php
<?php
// public/publish.php

$updateID = mercure_publish('my-topic',  json_encode(['key' => 'value']));

// Ghi vào log của FrankenPHP
error_log("update $updateID published", 4);
```

Chữ ký đầy đủ của hàm như sau:

```php
/**
 * @param string|string[] $topics Topic đầu tiên là topic chính (canonical), các topic còn lại là topic thay thế
 */
function mercure_publish(string|array $topics, string $data = '', bool $private = false, ?string $id = null, ?string $type = null, ?int $retry = null): string {}
```

Các subscriber khớp với topic chính hoặc bất kỳ topic thay thế nào đều sẽ nhận được bản cập nhật.
Chuỗi trả về là ID của bản cập nhật, dùng làm `Last-Event-ID` để nối lại luồng sự kiện.

`mercure_publish()` sẽ ném ngoại lệ `ValueError` khi bản cập nhật vi phạm giao thức, đáng chú ý khi:

- một topic trỏ tới không gian tên `/.well-known/mercure` (được dành riêng cho hub), hoặc bằng `*` (được dành riêng cho wildcard matcher);
- `$id` bắt đầu bằng `#`, có giá trị là `earliest` hoặc chứa ký tự điều khiển;
- `$type` là `mercure` (dành riêng cho các sự kiện do hub tạo ra) hoặc chứa ký tự điều khiển;
- `$data` không phải chuỗi UTF-8 hợp lệ;
- `$retry` là số âm.

Một ngoại lệ `TypeError` được ném khi `$topics` là một mảng chứa phần tử không phải chuỗi.
Một ngoại lệ `RuntimeException` được ném khi chưa cấu hình hub nào hoặc khi hub không thể phân phối bản cập nhật.

#### Xuất bản từ lệnh CLI

`mercure_publish()` chỉ khả dụng bên trong máy chủ web và các worker.
`frankenphp php-cli` không chạy hub nên hàm này không tồn tại ở đó.
Các lệnh CLI, chẳng hạn cron job hoặc queue consumer, cần xuất bản qua endpoint POST của hub,
sử dụng [`file_get_contents()`](#sử-dụng-file_get_contents) hoặc [thành phần Symfony Mercure](#sử-dụng-symfony-mercure).

> [!WARNING]
>
> Hãy cẩn trọng khi kiểm tra tính khả dụng của hàm (feature detection): nhiều framework, bao gồm Symfony và Laravel, chạy mã ở môi trường CLI để dựng service container và khởi tạo cache.
> Lời gọi `function_exists('mercure_publish')` thực thi ở CLI sẽ trả về `false`, và nếu kết quả đó bị lưu cache thì sẽ vô hiệu hóa `mercure_publish()` cả trên máy chủ web.
> Hãy kiểm tra sự tồn tại của hàm ngay tại thời điểm xuất bản, đừng kiểm tra lúc dựng container hay cấu hình.

### Sử dụng `file_get_contents()`

Để gửi bản cập nhật tới các subscriber đang kết nối, hãy gửi một request POST có xác thực tới Mercure hub với các tham số `topic` và `data`:

```php
<?php
// public/publish.php

// Một access token được ký bằng khóa của "issuer" đã cấu hình trong Caddyfile
$jwt = generate_access_token();

$updateID = file_get_contents('https://localhost/.well-known/mercure', context: stream_context_create(['http' => [
    'method'  => 'POST',
    'header'  => "Content-type: application/x-www-form-urlencoded\r\nAuthorization: Bearer " . $jwt,
    'content' => http_build_query([
        'topic' => 'my-topic',
        'data' => json_encode(['key' => 'value']),
    ]),
]]));

// Ghi vào log của FrankenPHP
error_log("update $updateID published", 4);
```

Token này là một [OAuth 2.0 access token](https://www.rfc-editor.org/rfc/rfc9068), được ký bằng khóa của khối `issuer` trong `Caddyfile`.
Header của nó phải chứa `"typ": "at+jwt"`, và payload phải cấp quyền hành động `publish` trên mọi topic của bản cập nhật:

```json
{
  "iss": "https://localhost",
  "aud": "https://localhost/.well-known/mercure",
  "exp": 4102444800,
  "authorization_details": [
    {
      "type": "https://mercure.rocks/authorization-detail",
      "actions": ["publish"],
      "topics": [{ "match": "my-topic" }]
    }
  ]
}
```

`iss` phải là định danh của khối `issuer`, và `aud` là URL của hub.
Xem [tài liệu Mercure](https://mercure.rocks/docs/concepts/authorization) để biết thêm về cơ chế phân quyền.

Hãy tạo các token này một cách động bằng một [thư viện JWT](https://www.jwt.io/libraries?programming_language=php) đáng tin cậy: giao thức bắt buộc có thời hạn hết hiệu lực (`exp`), nên không thể mã hóa cứng (hardcode).

> [!WARNING]
>
> Các token của giao thức Mercure 0.x dùng claim `mercure` mặc định sẽ bị từ chối.
> FrankenPHP được biên dịch kèm các build tag `deprecated_topic` và `deprecated_claim` của hub, nên thêm `protocol_version_compatibility 8` vào khối `mercure` sẽ cho phép chấp nhận lại chúng trong quá trình chuyển đổi.
> Chế độ này nới lỏng việc xác thực access token: hãy gỡ bỏ ngay khi các client của bạn đã phát hành token chuẩn 1.0.

### Sử dụng Symfony Mercure

Ngoài ra, bạn có thể dùng [Symfony Mercure Component](https://symfony.com/components/Mercure), một thư viện PHP độc lập.

Thư viện này xử lý việc tạo JWT, xuất bản cập nhật cũng như phân quyền dựa trên cookie cho subscriber.
Hỗ trợ giao thức Mercure 1.0 yêu cầu `symfony/mercure` từ phiên bản 0.8 trở lên.

Trước tiên, cài đặt thư viện bằng Composer:

```console
composer require symfony/mercure lcobucci/jwt
```

Sau đó, bạn có thể sử dụng như sau:

```php
<?php
// public/publish.php

require __DIR__ . '/../vendor/autoload.php';

const JWT_SECRET = '!ChangeThisMercureHubJWTSecretKey!'; // Phải trùng với publisher jwt trong Caddyfile

// Thiết lập bộ cung cấp JWT token, phát hành access token chuẩn Mercure 1.0
$jwFactory = new \Symfony\Component\Mercure\Jwt\LcobucciFactory(
    JWT_SECRET,
    jwtLifetime: 3600,
    protocolVersion: \Symfony\Component\Mercure\ProtocolVersion::V1,
);
$provider = new \Symfony\Component\Mercure\Jwt\FactoryTokenProvider(
    $jwFactory,
    [new \Symfony\Component\Mercure\Jwt\Grant([\Symfony\Component\Mercure\Jwt\Grant::ACTION_PUBLISH], ['*'])],
    [
        'iss' => 'https://localhost',
        'aud' => 'https://localhost/.well-known/mercure',
        // Bắt buộc theo RFC 9068: subject và client được cấp token
        'sub' => 'https://localhost',
        'client_id' => 'https://localhost',
    ],
);

$hub = new \Symfony\Component\Mercure\Hub(
    'https://localhost/.well-known/mercure',
    $provider,
    protocolVersion: \Symfony\Component\Mercure\ProtocolVersion::V1,
);
// Tuần tự hóa bản cập nhật và đẩy tới hub để phát quảng bá tới các client
$updateID = $hub->publish(new \Symfony\Component\Mercure\Update('my-topic', json_encode(['key' => 'value'])));

// Ghi vào log của FrankenPHP
error_log("update $updateID published", 4);
```

Mercure cũng được hỗ trợ gốc bởi:

- [Laravel](laravel.md#hỗ-trợ-mercure)
- [Symfony](https://symfony.com/doc/current/mercure.html)
- [API Platform](https://api-platform.com/docs/core/mercure/)
