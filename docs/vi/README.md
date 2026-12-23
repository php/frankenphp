# FrankenPHP: máy chủ ứng dụng hiện đại cho PHP

<h1 align="center"><a href="https://frankenphp.dev"><img src="../../frankenphp.png" alt="FrankenPHP" width="600"></a></h1>

FrankenPHP là máy chủ ứng dụng hiện đại dành cho PHP, được xây dựng trên nền máy chủ web [Caddy](https://caddyserver.com/).

FrankenPHP nâng tầm sức mạnh cho ứng dụng PHP nhờ những tính năng nổi bật: [_Early Hints_](https://frankenphp.dev/docs/early-hints/), [chế độ worker](https://frankenphp.dev/docs/worker/), [tính năng thời gian thực](https://frankenphp.dev/docs/mercure/), [hot reload](https://frankenphp.dev/docs/hot-reload/), HTTPS tự động, hỗ trợ HTTP/2 và HTTP/3...

FrankenPHP hoạt động với mọi ứng dụng PHP và giúp các dự án Laravel cũng như Symfony nhanh hơn bao giờ hết nhờ tích hợp chính thức với chế độ worker.

FrankenPHP cũng có thể được sử dụng như một thư viện Go độc lập để nhúng PHP vào bất kỳ ứng dụng nào sử dụng `net/http`.

[**Tìm hiểu thêm** tại _frankenphp.dev_](https://frankenphp.dev) và trong bộ slide giới thiệu này:

<a href="https://dunglas.dev/2022/10/frankenphp-the-modern-php-app-server-written-in-go/"><img src="https://dunglas.dev/wp-content/uploads/2022/10/frankenphp.png" alt="Slides" width="600"></a>

## Bắt đầu nhanh

### Script cài đặt

Trên Linux và macOS, sao chép dòng lệnh sau vào terminal để tự động cài đặt phiên bản phù hợp với nền tảng của bạn:

```console
curl https://frankenphp.dev/install.sh | sh
```

Trên Windows, chạy lệnh sau trong PowerShell:

```powershell
irm https://frankenphp.dev/install.ps1 | iex
```

### Tệp nhị phân độc lập

Chúng tôi cung cấp các tệp nhị phân FrankenPHP cho Linux, macOS (Apple Silicon) và Windows tích hợp sẵn [PHP 8.5](https://www.php.net/releases/8.5/).

Các tệp nhị phân Linux được liên kết tĩnh (statically linked), do đó có thể chạy trên mọi bản phân phối Linux mà không cần cài thêm thư viện phụ thuộc nào. Các tệp nhị phân macOS cũng hoàn toàn độc lập.
Chúng đi kèm hầu hết các PHP extension phổ biến.
Gói lưu trữ cho Windows đi kèm tệp nhị phân PHP chính thức dành cho Windows.

[Tải xuống FrankenPHP](https://github.com/php/frankenphp/releases)

Tệp nhị phân của bản phát hành mới nhất được build lại hằng ngày để cập nhật các bản vá bảo mật PHP. Xem [cách xác minh và cố định phiên bản](https://frankenphp.dev/docs/production/#cập-nhật-tệp-nhị-phân-độc-lập).

### Gói rpm

Nhóm duy trì dự án cung cấp các gói rpm cho mọi hệ thống sử dụng `dnf`. Để cài đặt, chạy:

```console
sudo dnf install https://rpm.henderkes.com/static-php-1-0.noarch.rpm
sudo dnf module enable php-zts:static-8.5 # có sẵn từ 8.2 đến 8.5
sudo dnf install frankenphp
```

**Cài đặt extension:** `sudo dnf install php-zts-<extension>`

Với các extension không có sẵn mặc định, hãy dùng [PIE](https://github.com/php/pie):

```console
sudo dnf install pie-zts
sudo pie-zts install asgrim/example-pie-extension
```

### Gói deb

Nhóm duy trì dự án cung cấp các gói deb cho mọi hệ thống sử dụng `apt`. Để cài đặt, chạy:

```console
VERSION=85 # có sẵn từ 82 đến 85
sudo curl https://pkg.henderkes.com/api/packages/${VERSION}/debian/repository.key -o /etc/apt/keyrings/static-php${VERSION}.asc
echo "deb [signed-by=/etc/apt/keyrings/static-php${VERSION}.asc] https://pkg.henderkes.com/api/packages/${VERSION}/debian php-zts main" | sudo tee -a /etc/apt/sources.list.d/static-php${VERSION}.list
sudo apt update
sudo apt install frankenphp
```

**Cài đặt extension:** `sudo apt install php-zts-<extension>`

Với các extension không có sẵn mặc định, hãy dùng [PIE](https://github.com/php/pie):

```console
sudo apt install pie-zts
sudo pie-zts install asgrim/example-pie-extension
```

### Gói apk

Nhóm duy trì dự án cung cấp các gói apk cho mọi hệ thống sử dụng `apk`. Để cài đặt, chạy:

```console
VERSION=85 # có sẵn từ 82 đến 85
echo "https://pkg.henderkes.com/api/packages/${VERSION}/alpine/main/php-zts" | sudo tee -a /etc/apk/repositories
KEYFILE=$(curl -sJOw '%{filename_effective}' https://pkg.henderkes.com/api/packages/${VERSION}/alpine/key)
sudo mv ${KEYFILE} /etc/apk/keys/ &&
sudo apk update &&
sudo apk add frankenphp
```

**Cài đặt extension:** `sudo apk add php-zts-<extension>`

Với các extension không có sẵn mặc định, hãy dùng [PIE](https://github.com/php/pie):

```console
sudo apk add pie-zts
sudo pie-zts install asgrim/example-pie-extension
```

### Homebrew

FrankenPHP cũng có sẵn dưới dạng gói [Homebrew](https://brew.sh) cho macOS và Linux.

```console
brew install dunglas/frankenphp/frankenphp
```

**Cài đặt extension:** Sử dụng [PIE](https://github.com/php/pie).

### Cách sử dụng

Để phục vụ nội dung trong thư mục hiện tại, chạy:

```console
frankenphp php-server
```

Bạn cũng có thể chạy các script dòng lệnh với:

```console
frankenphp php-cli /path/to/your/script.php
```

Với các gói deb và rpm, bạn cũng có thể khởi động dịch vụ systemd:

```console
sudo systemctl start frankenphp
```

### Docker

Ngoài ra, dự án còn cung cấp sẵn các [Docker image](https://frankenphp.dev/docs/docker/):

```console
docker run -v .:/app/public \
    -p 80:80 -p 443:443 -p 443:443/udp \
    dunglas/frankenphp
```

Truy cập `https://localhost` và trải nghiệm!

> [!TIP]
>
> Không dùng `https://127.0.0.1`. Hãy truy cập `https://localhost` và chấp nhận chứng chỉ tự ký.
> Sử dụng [biến môi trường `SERVER_NAME`](config.md#biến-môi-trường) để thay đổi tên miền cần dùng.

## Tài liệu

- [Chế độ cổ điển](https://frankenphp.dev/docs/classic/)
- [Chế độ worker](https://frankenphp.dev/docs/worker/)
- [Chuyển đổi từ Nginx/PHP-FPM](https://frankenphp.dev/docs/migrate/)
- [Hỗ trợ Early Hints (mã trạng thái HTTP 103)](https://frankenphp.dev/docs/early-hints/)
- [Thời gian thực (Real-time)](https://frankenphp.dev/docs/mercure/)
- [Ghi log](https://frankenphp.dev/docs/logging/)
- [Hot reload](https://frankenphp.dev/docs/hot-reload/)
- [Phục vụ tệp tĩnh kích thước lớn hiệu quả](https://frankenphp.dev/docs/x-sendfile/)
- [Cấu hình](https://frankenphp.dev/docs/config/)
- [Viết PHP extension bằng Go](https://frankenphp.dev/docs/extensions/)
- [Docker image](https://frankenphp.dev/docs/docker/)
- [Triển khai production](https://frankenphp.dev/docs/production/)
- [Tối ưu hóa hiệu năng](https://frankenphp.dev/docs/performance/)
- [Tạo ứng dụng PHP **độc lập**, tự thực thi](https://frankenphp.dev/docs/embed/)
- [Tạo tệp nhị phân tĩnh (static binary)](https://frankenphp.dev/docs/static/)
- [Biên dịch từ mã nguồn](https://frankenphp.dev/docs/compile/)
- [Khả năng quan sát (Observability)](https://frankenphp.dev/docs/observability/)
- [Tích hợp WordPress](https://frankenphp.dev/docs/wordpress/)
- [Tích hợp Symfony](https://frankenphp.dev/docs/symfony/)
- [Tích hợp Laravel](https://frankenphp.dev/docs/laravel/)
- [Tích hợp Yii3](https://frankenphp.dev/docs/yii3/)
- [Các vấn đề đã biết](https://frankenphp.dev/docs/known-issues/)
- [Ứng dụng demo (Symfony) và benchmark](https://github.com/dunglas/frankenphp-demo)
- [Sử dụng như thư viện Go](https://frankenphp.dev/docs/library/)
- [Tài liệu thư viện Go](https://pkg.go.dev/github.com/dunglas/frankenphp)
- [Đóng góp và gỡ lỗi](https://frankenphp.dev/docs/contributing/)
- [Cấu trúc bên trong (tổng quan kiến trúc)](internals.md)

## Ví dụ và bộ khung khởi tạo

- [Symfony](https://frankenphp.dev/docs/symfony/)
- [API Platform](https://api-platform.com/docs/symfony)
- [Laravel](https://frankenphp.dev/docs/laravel/)
- [Yii3](https://frankenphp.dev/docs/yii3/)
- [Sulu](https://sulu.io/blog/running-sulu-with-frankenphp)
- [WordPress](https://github.com/StephenMiracle/frankenwp)
- [Drupal](https://github.com/dunglas/frankenphp-drupal)
- [Joomla](https://github.com/alexandreelise/frankenphp-joomla)
- [TYPO3](https://github.com/ochorocho/franken-typo3)
- [Magento2](https://github.com/ekino/frankenphp-magento2)
- [WoltLab Suite](https://github.com/SoftCreatRMedia/frankenphp-woltlab-suite)
