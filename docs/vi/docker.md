---
title: "Docker image FrankenPHP: build, cấu hình và mở rộng"
description: Build Docker image FrankenPHP tùy chỉnh, cài đặt PHP extension và Caddy module, chạy bằng người dùng không phải root, tăng cường bảo mật với distroless và bật chế độ worker mặc định.
---

# Build Docker image tùy chỉnh

Các [Docker image FrankenPHP](https://hub.docker.com/r/dunglas/frankenphp) được xây dựng dựa trên [các Docker image PHP chính thức](https://hub.docker.com/_/php/).
Cả biến thể Debian và Alpine Linux đều được cung cấp cho các kiến trúc phổ biến.
Biến thể Debian được khuyến nghị sử dụng.

Các biến thể cho PHP 8.2, 8.3, 8.4, 8.5 và 8.6 đều có sẵn.
Giống như các image PHP chính thức, các biến thể PHP 8.6 không còn đi kèm sẵn extension `mbstring` và PECL: hãy [cài đặt chúng](#cách-cài-đặt-thêm-php-extension) bằng `install-php-extensions`.

Các tag tuân theo quy ước: `dunglas/frankenphp:<frankenphp-version>-php<php-version>-<os>`

- `<frankenphp-version>` và `<php-version>` lần lượt là số phiên bản của FrankenPHP và PHP, từ phiên bản chính (ví dụ `1`), phụ (`1.2`) đến bản vá (`1.2.3`).
- `<os>` có thể là `trixie` (cho Debian Trixie), `bookworm` (cho Debian Bookworm) hoặc `alpine` (cho phiên bản ổn định mới nhất của Alpine).

[Xem danh sách tag](https://hub.docker.com/r/dunglas/frankenphp/tags).

## Cách sử dụng Docker image FrankenPHP

Tạo một tệp `Dockerfile` trong dự án của bạn:

```dockerfile
FROM dunglas/frankenphp

COPY . /app/public
```

Sau đó, chạy các lệnh sau để build và khởi chạy Docker image:

```console
docker build -t my-php-app .
docker run -it --rm --name my-running-app my-php-app
```

## Cách tinh chỉnh cấu hình Docker của FrankenPHP

Để thuận tiện, một [tệp `Caddyfile` mặc định](https://github.com/php/frankenphp/blob/main/caddy/frankenphp/Caddyfile) tích hợp sẵn
các biến môi trường hữu ích đã được đính kèm trong image.

## Cách cài đặt thêm PHP extension

Script [`docker-php-extension-installer`](https://github.com/mlocati/docker-php-extension-installer) đã được tích hợp sẵn trong base image.
Việc cài đặt thêm PHP extension rất đơn giản:

```dockerfile
FROM dunglas/frankenphp

# thêm các extension bổ sung tại đây:
RUN install-php-extensions \
	pdo_mysql \
	gd \
	intl \
	zip \
	opcache
```

## Cách cài đặt thêm Caddy module

FrankenPHP được xây dựng trên nền Caddy, do đó mọi [Caddy module](https://caddyserver.com/docs/modules/) đều có thể dùng với FrankenPHP.

Cách dễ nhất để cài đặt các Caddy module tùy chỉnh là sử dụng [xcaddy](https://github.com/caddyserver/xcaddy):

```dockerfile
FROM dunglas/frankenphp:builder AS builder

# Sao chép xcaddy vào builder image
COPY --from=caddy:builder /usr/bin/xcaddy /usr/bin/xcaddy

# Phải bật CGO để biên dịch FrankenPHP
RUN CGO_ENABLED=1 \
    XCADDY_SETCAP=1 \
    XCADDY_GO_BUILD_FLAGS="-ldflags='-w -s' -tags=nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim" \
    CGO_CFLAGS=$(php-config --includes) \
    CGO_LDFLAGS="$(php-config --ldflags) $(php-config --libs)" \
    xcaddy build \
        --output /usr/local/bin/frankenphp \
        --with github.com/dunglas/frankenphp=./ \
        --with github.com/dunglas/frankenphp/caddy=./caddy/ \
        --with github.com/dunglas/caddy-cbrotli \
        # Mercure và Vulcain có sẵn trong bản build chính thức, nhưng bạn có thể bỏ đi nếu muốn
        --with github.com/dunglas/mercure/caddy \
        --with github.com/dunglas/vulcain/caddy
        # Thêm các Caddy module bổ sung tại đây

FROM dunglas/frankenphp AS runner

# Thay thế tệp nhị phân chính thức bằng tệp nhị phân chứa các module tùy chỉnh của bạn
COPY --from=builder /usr/local/bin/frankenphp /usr/local/bin/frankenphp
```

Image `builder` do FrankenPHP cung cấp đã chứa sẵn phiên bản `libphp` biên dịch sẵn.
Các [builder image](https://hub.docker.com/r/dunglas/frankenphp/tags?name=builder) có sẵn cho mọi phiên bản FrankenPHP và PHP, trên cả Debian lẫn Alpine.

> [!TIP]
>
> Nếu bạn đang dùng Alpine Linux và Symfony,
> bạn có thể cần [tăng kích thước stack mặc định](compile.md#sử-dụng-xcaddy).

## Bật chế độ worker mặc định

Đặt biến môi trường `FRANKENPHP_CONFIG` để khởi động FrankenPHP kèm một script worker:

```dockerfile
FROM dunglas/frankenphp

# ...

ENV FRANKENPHP_CONFIG="worker ./public/index.php"
```

## Sử dụng volume trong môi trường phát triển

Để phát triển thuận tiện với FrankenPHP, hãy gắn (mount) thư mục chứa mã nguồn ứng dụng trên máy chủ host vào Docker container dưới dạng volume:

```console
docker run -v $PWD:/app/public -p 80:80 -p 443:443 -p 443:443/udp --tty my-php-app
```

> [!TIP]
>
> Tùy chọn `--tty` giúp hiển thị log ở định dạng dễ đọc cho người thay vì JSON.

Với Docker Compose:

```yaml
# compose.yaml

services:
  php:
    image: dunglas/frankenphp
    # bỏ chú thích dòng sau nếu muốn dùng Dockerfile tùy chỉnh
    #build: .
    # bỏ chú thích dòng sau nếu chạy trong môi trường production
    # restart: always
    ports:
      - "80:80" # HTTP
      - "443:443" # HTTPS
      - "443:443/udp" # HTTP/3
    volumes:
      - ./:/app/public
      - caddy_data:/data
      - caddy_config:/config
    # chú thích dòng sau trong môi trường production; nó giúp hiển thị log dễ đọc khi phát triển
    tty: true

# Các volume cần thiết cho chứng chỉ và cấu hình của Caddy
volumes:
  caddy_data:
  caddy_config:
```

## Chạy với người dùng không phải root (non-root)

FrankenPHP có thể chạy dưới quyền một người dùng không phải root trong Docker.

Dưới đây là một `Dockerfile` mẫu thực hiện việc này:

```dockerfile
FROM dunglas/frankenphp

ARG USER=appuser

RUN <<-EOF
	# Dùng "adduser -D ${USER}" cho các bản phân phối dựa trên Alpine
	useradd ${USER}
	# Cấp thêm quyền capability để lắng nghe trên cổng 80 và 443
	setcap CAP_NET_BIND_SERVICE=+eip /usr/local/bin/frankenphp
	# Cấp quyền ghi cho /config/caddy và /data/caddy
	chown -R ${USER}:${USER} /config/caddy /data/caddy
EOF

USER ${USER}
```

### Chạy không cần bất kỳ capability nào

Ngay cả khi chạy không dùng quyền root, FrankenPHP vẫn cần capability `CAP_NET_BIND_SERVICE` để gắn
máy chủ web lên các cổng đặc quyền (80 và 443).

Nếu bạn chạy FrankenPHP trên một cổng không đặc quyền (từ 1024 trở lên), bạn hoàn toàn có thể chạy
máy chủ web dưới quyền người dùng non-root mà không cần bất kỳ capability nào:

```dockerfile
FROM dunglas/frankenphp

ARG USER=appuser

RUN <<-EOF
	# Dùng "adduser -D ${USER}" cho các bản phân phối dựa trên Alpine
	useradd ${USER}
	# Gỡ bỏ capability mặc định
	setcap -r /usr/local/bin/frankenphp
	# Cấp quyền ghi cho /config/caddy và /data/caddy
	chown -R ${USER}:${USER} /config/caddy /data/caddy
EOF

USER ${USER}
```

Tiếp theo, đặt biến môi trường `SERVER_NAME` để sử dụng một cổng không đặc quyền.
Ví dụ: `:8000`

## Cập nhật Docker image FrankenPHP

Các Docker image được build lại:

- khi có một bản phát hành mới được gắn tag
- hằng ngày vào 4 giờ sáng UTC, nếu có phiên bản mới của các Docker image PHP chính thức

Các tag như `latest` hoặc `1-php8.6` sẽ được cập nhật trỏ sang image mới, trong khi digest không bao giờ thay đổi.
Để cố định chính xác một image, hãy tham chiếu theo digest. Các tệp nhị phân độc lập cũng áp dụng [chính sách cập nhật tương tự](production.md#cập-nhật-tệp-nhị-phân-độc-lập).

## Tăng cường bảo mật image (Hardening)

Để giảm thiểu hơn nữa bề mặt tấn công và kích thước Docker image FrankenPHP của bạn, bạn có thể xây dựng chúng dựa trên image
[Google distroless](https://github.com/GoogleContainerTools/distroless) hoặc
[Docker hardened](https://www.docker.com/products/hardened-images).

> [!WARNING]
> Các base image tối giản này không bao gồm shell hay trình quản lý gói, nên việc gỡ lỗi sẽ khó khăn hơn.
> Vì vậy, chúng chỉ được khuyến nghị dùng cho môi trường production nơi bảo mật là ưu tiên hàng đầu.

Khi cần thêm PHP extension, bạn sẽ cần một tầng build trung gian:

```dockerfile
FROM dunglas/frankenphp AS builder

# Thêm các PHP extension bổ sung tại đây
RUN install-php-extensions pdo_mysql pdo_pgsql #...

# Sao chép các thư viện chia sẻ của frankenphp và tất cả extension đã cài vào thư mục tạm
# Bạn cũng có thể làm thủ công bằng cách phân tích đầu ra của ldd trên tệp nhị phân frankenphp và từng tệp .so của extension
RUN <<-EOF
	apt-get update
	apt-get install -y --no-install-recommends libtree
	mkdir -p /tmp/libs
	for target in $(which frankenphp) \
		$(find "$(php -r 'echo ini_get("extension_dir");')" -maxdepth 2 -name "*.so"); do
		libtree -pv "$target" 2>/dev/null | grep -oP '(?:── )\K/\S+(?= \[)' | while IFS= read -r lib; do
			[ -f "$lib" ] && cp -n "$lib" /tmp/libs/
		done
	done
EOF


# Base image Debian distroless, đảm bảo khớp với phiên bản Debian của tầng builder
FROM gcr.io/distroless/base-debian13
# Hoặc dùng Docker hardened image thay thế
# FROM dhi.io/debian:13

COPY --from=builder /usr/local/bin/frankenphp /usr/local/bin/frankenphp
COPY --from=builder /usr/local/lib/php/extensions /usr/local/lib/php/extensions
COPY --from=builder /tmp/libs /usr/lib

COPY --from=builder /usr/local/etc/php/conf.d /usr/local/etc/php/conf.d
COPY --from=builder /usr/local/etc/php/php.ini-production /usr/local/etc/php/php.ini

# Các thư mục cấu hình và dữ liệu phải có quyền ghi cho nonroot, kể cả khi root filesystem ở chế độ chỉ đọc
ENV XDG_CONFIG_HOME=/config XDG_DATA_HOME=/data
COPY --from=builder --chown=nonroot:nonroot /data /data
COPY --from=builder --chown=nonroot:nonroot /config /config

# Sao chép ứng dụng của bạn (giữ quyền sở hữu thuộc root) và Caddyfile
COPY . /app
COPY Caddyfile /etc/caddy/Caddyfile

USER nonroot
WORKDIR /app

ENTRYPOINT ["/usr/local/bin/frankenphp", "run", "--config", "/etc/caddy/Caddyfile"]
```

## Phiên bản phát triển (Development versions)

Các phiên bản phát triển có sẵn trên Docker repository [`dunglas/frankenphp-dev`](https://hub.docker.com/repository/docker/dunglas/frankenphp-dev).
Một bản build mới sẽ được kích hoạt mỗi khi có commit được đẩy lên nhánh `main` của GitHub repository.

Các tag `latest*` trỏ tới commit mới nhất của nhánh `main`.
Các tag theo định dạng `sha-<git-commit-hash>` cũng được cung cấp sẵn.
