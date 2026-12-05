---
title: Triển khai FrankenPHP trên môi trường production
description: Triển khai ứng dụng PHP lên production với FrankenPHP và Docker Compose trên một máy chủ Linux đơn lẻ, bao gồm cấu hình TLS, reverse proxy, triển khai đa node hoặc chạy gốc trên Windows.
---

# Triển khai trên môi trường production

Trong hướng dẫn này, chúng ta sẽ tìm hiểu cách triển khai một ứng dụng PHP trên một máy chủ đơn lẻ bằng Docker Compose.

Nếu bạn đang dùng Symfony, hãy ưu tiên đọc mục "[Deploy in production](https://github.com/dunglas/symfony-docker/blob/main/docs/production.md)" trong tài liệu của dự án Symfony Docker (dự án này sử dụng FrankenPHP).

Nếu bạn đang dùng API Platform (cũng sử dụng FrankenPHP), hãy tham khảo [tài liệu triển khai của framework](https://api-platform.com/docs/deployment/).

## Chuẩn bị ứng dụng của bạn

Trước tiên, tạo một tệp `Dockerfile` tại thư mục gốc của dự án PHP:

```dockerfile
FROM dunglas/frankenphp

# Đảm bảo thay thế "your-domain-name.example.com" bằng tên miền thực của bạn
ENV SERVER_NAME=your-domain-name.example.com
# Nếu muốn tắt HTTPS, hãy dùng giá trị này thay thế:
#ENV SERVER_NAME=:80

# Nếu dự án không dùng thư mục "public" làm thư mục gốc web, bạn có thể đặt tại đây:
# ENV SERVER_ROOT=web/

# Bật các thiết lập PHP cho môi trường production
RUN mv "$PHP_INI_DIR/php.ini-production" "$PHP_INI_DIR/php.ini"

# Sao chép các tệp PHP của dự án vào thư mục public
COPY . /app/public
# Nếu dùng Symfony hoặc Laravel, bạn cần sao chép toàn bộ dự án thay vào đó:
#COPY . /app
```

Tham khảo "[Build Docker image tùy chỉnh](docker.md)" để biết thêm chi tiết và tùy chọn,
cũng như cách tùy biến cấu hình, cài đặt PHP extension và Caddy module.

Nếu dự án của bạn sử dụng Composer,
hãy đảm bảo tích hợp Composer vào Docker image và cài đặt đầy đủ các gói phụ thuộc.

Tiếp theo, thêm một tệp `compose.yaml`:

```yaml
# compose.yaml
services:
  php:
    image: dunglas/frankenphp
    restart: always
    ports:
      - "80:80" # HTTP
      - "443:443" # HTTPS
      - "443:443/udp" # HTTP/3
    volumes:
      - caddy_data:/data
      - caddy_config:/config

# Các volume cần thiết cho chứng chỉ và cấu hình của Caddy
volumes:
  caddy_data:
  caddy_config:
```

> [!NOTE]
>
> Các ví dụ trên dành cho môi trường production.
> Trong môi trường phát triển, bạn có thể muốn dùng volume, cấu hình PHP khác và giá trị khác cho biến môi trường `SERVER_NAME`.
>
> Hãy xem qua dự án [Symfony Docker](https://github.com/dunglas/symfony-docker)
> (sử dụng FrankenPHP) để tham khảo ví dụ nâng cao hơn với multi-stage image,
> Composer, PHP extension bổ sung, v.v.

Cuối cùng, nếu bạn dùng Git, hãy commit các tệp này và đẩy lên repository.

## Chuẩn bị máy chủ

Để triển khai ứng dụng lên production, bạn cần một máy chủ.
Trong hướng dẫn này, chúng ta sẽ dùng máy ảo của DigitalOcean, nhưng bất kỳ máy chủ Linux nào đều hoạt động tương tự.
Nếu bạn đã có sẵn máy chủ Linux cài đặt Docker, bạn có thể chuyển thẳng sang bước [Cấu hình tên miền](#cấu-hình-tên-miền).

Nếu chưa có, hãy dùng [liên kết giới thiệu DigitalOcean này](https://m.do.co/c/5d8aabe3ab80) để nhận $200 tín dụng miễn phí, tạo tài khoản rồi nhấn "Create a Droplet".
Sau đó, nhấn vào tab "Marketplace" trong mục "Choose an image" và tìm ứng dụng tên là "Docker".
Thao tác này sẽ khởi tạo sẵn một máy chủ Ubuntu đã cài đặt phiên bản Docker và Docker Compose mới nhất!

Cho mục đích thử nghiệm, các gói rẻ nhất là đủ.
Với môi trường production thực tế, bạn nên chọn một gói trong nhóm "general purpose" phù hợp với nhu cầu.

![Triển khai FrankenPHP trên DigitalOcean với Docker](../digitalocean-droplet.png)

Bạn có thể giữ mặc định các thiết lập khác hoặc tinh chỉnh theo nhu cầu.
Đừng quên thêm SSH key hoặc đặt mật khẩu rồi nhấn nút "Finalize and create".

Chờ vài giây trong lúc Droplet được khởi tạo.
Khi Droplet đã sẵn sàng, kết nối bằng SSH:

```console
ssh root@<droplet-ip>
```

## Cấu hình tên miền

Trong hầu hết trường hợp, bạn sẽ muốn gắn một tên miền cho trang web của mình.
Nếu chưa sở hữu tên miền, bạn cần mua một tên miền qua nhà đăng ký tên miền (registrar).

Sau đó, tạo một bản ghi DNS loại `A` cho tên miền của bạn trỏ tới địa chỉ IP của máy chủ:

```dns
your-domain-name.example.com.  IN  A     207.154.233.113
```

Ví dụ với dịch vụ DigitalOcean Domains ("Networking" > "Domains"):

![Cấu hình DNS trên DigitalOcean](../digitalocean-dns.png)

> [!NOTE]
>
> Let's Encrypt — dịch vụ mặc định mà FrankenPHP dùng để tự động cấp chứng chỉ TLS — không hỗ trợ địa chỉ IP trần. Bạn bắt buộc phải có tên miền để sử dụng Let's Encrypt.

## Triển khai FrankenPHP với Docker Compose

Sao chép dự án lên máy chủ bằng `git clone`, `scp` hoặc công cụ khác phù hợp với bạn.
Nếu dùng GitHub, bạn nên sử dụng [deploy key](https://docs.github.com/en/free-pro-team@latest/developers/overview/managing-deploy-keys#deploy-keys).
Deploy key cũng được [GitLab hỗ trợ](https://docs.gitlab.com/ee/user/project/deploy_keys/).

Ví dụ với Git:

```console
git clone git@github.com:<username>/<project-name>.git
```

Di chuyển vào thư mục chứa dự án (`<project-name>`) và khởi chạy ứng dụng ở chế độ production:

```console
docker compose up --wait
```

Máy chủ của bạn đã sẵn sàng hoạt động, và chứng chỉ HTTPS đã được tự động cấp phát.
Truy cập `https://your-domain-name.example.com` và trải nghiệm!

> [!CAUTION]
>
> Docker có sử dụng lớp bộ nhớ đệm (cache layer), hãy đảm bảo bản build luôn mới nhất cho mỗi lần triển khai hoặc build lại dự án với tùy chọn `--no-cache` để tránh lỗi do cache cũ.

## Chạy phía sau reverse proxy

Nếu FrankenPHP chạy phía sau một reverse proxy hoặc load balancer (ví dụ: Nginx, AWS ELB, Google Cloud LB),
bạn phải cấu hình [tùy chọn toàn cục `trusted_proxies`](https://caddyserver.com/docs/caddyfile/options#trusted-proxies) trong `Caddyfile`
để Caddy tin cậy các header `X-Forwarded-*` gửi đến:

```caddyfile
{
	servers {
		trusted_proxies static <your-IPs>
	}
}
```

Thay thế `<your-IPs>` bằng các dải IP thực tế của proxy nếu cần.

Ngoài ra, PHP framework của bạn cũng phải được cấu hình để tin cậy proxy.
Ví dụ, đặt [biến môi trường `TRUSTED_PROXIES`](https://symfony.com/doc/current/deployment/proxies.html) cho Symfony,
hoặc cấu hình [middleware `trustedproxies`](https://laravel.com/docs/requests#configuring-trusted-proxies) cho Laravel.

Nếu thiếu một trong hai cấu hình này, các header như `X-Forwarded-For` và `X-Forwarded-Proto` sẽ bị bỏ qua,
gây ra các lỗi như nhận diện sai HTTPS hoặc sai địa chỉ IP của client.

## Triển khai trên nhiều node

Nếu bạn muốn triển khai ứng dụng trên một cụm máy chủ, bạn có thể dùng [Docker Swarm](https://docs.docker.com/engine/swarm/stack-deploy/),
vốn tương thích trực tiếp với các tệp Compose ở trên.
Để triển khai trên Kubernetes, hãy tham khảo [Helm chart đi kèm API Platform](https://api-platform.com/docs/deployment/kubernetes/), vốn sử dụng FrankenPHP.

## Triển khai trên macOS

FrankenPHP cũng chạy gốc (native) trên macOS.

Cài đặt qua [Homebrew](https://brew.sh):

```console
brew install dunglas/frankenphp/frankenphp
```

Để chạy FrankenPHP ở chế độ nền và tự khởi động cùng hệ thống, dùng [`brew services`](https://github.com/Homebrew/homebrew-services):

```console
brew services start dunglas/frankenphp/frankenphp
```

Dịch vụ này chạy FrankenPHP với tệp cấu hình nằm tại `$(brew --prefix)/etc/Caddyfile`.

## Triển khai trên Windows

FrankenPHP chạy gốc trên Windows, hỗ trợ đầy đủ [chế độ worker](worker.md) và [hot reload](hot-reload.md).

Để cài đặt, chạy lệnh sau trong PowerShell:

```powershell
irm https://frankenphp.dev/install.ps1 | iex
```

Hoặc [tải gói lưu trữ cho Windows từ trang releases](https://github.com/php/frankenphp/releases).
Gói này bao gồm tệp thực thi FrankenPHP cùng tệp nhị phân PHP chính thức cho Windows.

Để chạy FrankenPHP ở chế độ nền và tự khởi động cùng máy, hãy đăng ký nó như một Windows service.
Theo [khuyến nghị của tài liệu Caddy](https://caddyserver.com/docs/running#windows-service), hãy dùng [WinSW](https://github.com/winsw/winsw):

1. Tải [phiên bản mới nhất của WinSW](https://github.com/winsw/winsw/releases) và lưu với tên `frankenphp-service.exe` trong thư mục chứa `frankenphp.exe`
2. Trong cùng thư mục đó, tạo tệp `frankenphp-service.xml`:

   ```xml
   <service>
     <id>frankenphp</id>
     <name>FrankenPHP</name>
     <description>The modern PHP app server (https://frankenphp.dev)</description>
     <executable>%BASE%\frankenphp.exe</executable>
     <arguments>run --config %BASE%\Caddyfile</arguments>
     <log mode="roll-by-time">
       <pattern>yyyy-MM-dd</pattern>
     </log>
   </service>
   ```

3. Cài đặt và khởi động dịch vụ:

   ```powershell
   .\frankenphp-service.exe install
   .\frankenphp-service.exe start
   ```

Các Windows service không hỗ trợ tải lại trực tiếp. Để áp dụng thay đổi cấu hình một cách êm ái (graceful reload) mà không cần khởi động lại dịch vụ, chạy:

```powershell
.\frankenphp.exe reload --config Caddyfile
```

## Cập nhật tệp nhị phân độc lập

Để cung cấp các bản vá bảo mật của PHP và thư viện mà không phải chờ phiên bản FrankenPHP mới, các tệp nhị phân đính kèm bản phát hành mới nhất được build lại hằng ngày
(vào nửa đêm UTC cho Linux và macOS, 8 giờ sáng UTC cho Windows) và thay thế các tệp cũ dưới cùng tên gọi.
Do đó checksum của chúng sẽ thay đổi từ ngày này sang ngày khác. Các tệp nhị phân thuộc các bản phát hành cũ hơn không được build lại.

Để kiểm tra phiên bản PHP bên trong một tệp nhị phân, chạy:

```console
frankenphp version
```

Mọi tệp nhị phân đều được ký bằng [GitHub artifact attestation](https://docs.github.com/actions/security-for-github-actions/using-artifact-attestations).
Để xác minh một tệp nhị phân thực sự được build bởi CI của FrankenPHP bất kể ngày tải xuống, hãy dùng [GitHub CLI](https://cli.github.com):

```console
gh attestation verify frankenphp-linux-x86_64 --repo php/frankenphp
```

Nếu quy trình triển khai của bạn đòi hỏi tệp nhị phân tái lập chính xác từng byte (chẳng hạn để cố định checksum), đừng tải trực tiếp từ trang releases lúc triển khai.
Thay vào đó, hãy lưu một bản sao đã xác minh vào kho artifact nội bộ của bạn, hoặc sử dụng [các Docker image](docker.md) được cố định theo digest (`dunglas/frankenphp@sha256:...`).
