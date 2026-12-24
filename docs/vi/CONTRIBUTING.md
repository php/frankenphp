# Đóng góp cho dự án

Để xem tổng quan kiến trúc của FrankenPHP (các loại thread, máy trạng thái, ranh giới CGO, luồng xử lý request), hãy xem [tài liệu Cấu trúc bên trong (Internals)](internals.md).

## Biên dịch PHP

### Với Docker (Linux)

Build Docker image dành cho phát triển:

```console
docker build -t frankenphp-dev -f dev.Dockerfile .
docker run --cap-add=SYS_PTRACE --security-opt seccomp=unconfined -p 8080:8080 -p 443:443 -p 443:443/udp -v $PWD:/go/src/app -it frankenphp-dev
```

Image này chứa sẵn các công cụ phát triển quen thuộc (Go, GDB, Valgrind...) và sử dụng các vị trí cấu hình PHP sau:

- `php.ini`: `/etc/frankenphp/php.ini` (có sẵn một tệp `php.ini` với các thiết lập mặc định cho môi trường phát triển).
- các tệp cấu hình bổ sung: `/etc/frankenphp/php.d/*.ini`
- các PHP extension: `/usr/lib/frankenphp/modules/`

Nếu phiên bản Docker của bạn thấp hơn 23.0, quá trình build sẽ gặp lỗi do [sự cố mẫu `.dockerignore`](https://github.com/moby/moby/pull/42676). Hãy thêm các thư mục sau vào `.dockerignore`:

```patch
 !testdata/*.php
 !testdata/*.txt
+!caddy
+!internal
```

### Không dùng Docker (Linux và macOS)

[Làm theo hướng dẫn biên dịch từ mã nguồn](https://frankenphp.dev/docs/compile/) và truyền thêm cờ cấu hình `--debug`.

## Chạy bộ kiểm thử

```console
export CGO_CFLAGS="-O0 -g $(php-config --includes)" CGO_LDFLAGS="$(php-config --ldflags) $(php-config --libs)"
go test -race -v ./...
```

## Caddy module

Build Caddy kèm Caddy module của FrankenPHP:

```console
cd caddy/frankenphp/
go build -tags nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim
cd ../../
```

Chạy Caddy kèm Caddy module của FrankenPHP:

```console
cd testdata/
../caddy/frankenphp/frankenphp run
```

Máy chủ lắng nghe tại `127.0.0.1:80`:

> [!NOTE]
> Nếu bạn đang dùng Docker, bạn sẽ cần ánh xạ (bind) cổng 80 của container hoặc chạy lệnh từ bên trong container

```console
curl -vk http://127.0.0.1/phpinfo.php
```

## Máy chủ kiểm thử tối giản

Build máy chủ kiểm thử tối giản:

```console
cd internal/testserver/
go build
cd ../../
```

Chạy máy chủ kiểm thử:

```console
cd testdata/
../internal/testserver/testserver
```

Máy chủ lắng nghe tại `127.0.0.1:8080`:

```console
curl -v http://127.0.0.1:8080/phpinfo.php
```

## Phát triển trên Windows

1. Cấu hình Git luôn sử dụng ký tự xuống dòng `lf`

   ```powershell
   git config --global core.autocrlf false
   git config --global core.eol lf
   ```

2. Cài đặt Visual Studio, Git và Go:

   ```powershell
   winget install -e --id Microsoft.VisualStudio.2022.Community --override "--passive --wait --add Microsoft.VisualStudio.Workload.NativeDesktop --add Microsoft.VisualStudio.Component.VC.Llvm.Clang --includeRecommended"
   winget install -e --id GoLang.Go
   winget install -e --id Git.Git
   ```

3. Cài đặt vcpkg:

   ```powershell
   cd C:\
   git clone https://github.com/microsoft/vcpkg
   .\vcpkg\bootstrap-vcpkg.bat
   ```

4. [Tải phiên bản mới nhất của thư viện watcher cho Windows](https://github.com/e-dant/watcher/releases) và giải nén vào thư mục `C:\watcher`
5. [Tải phiên bản **Thread Safe** mới nhất của PHP và PHP SDK cho Windows](https://windows.php.net/download/), giải nén vào hai thư mục `C:\php` và `C:\php-devel`
6. Clone Git repository của FrankenPHP:

   ```powershell
   git clone https://github.com/php/frankenphp C:\frankenphp
   cd C:\frankenphp
   ```

7. Cài đặt các thư viện phụ thuộc:

   ```powershell
   C:\vcpkg\vcpkg.exe install
   ```

8. Cấu hình các biến môi trường cần thiết (PowerShell):

   ```powershell
   $env:PATH += ';C:\Program Files\Microsoft Visual Studio\2022\Community\VC\Tools\Llvm\bin'
   $env:CC = 'clang'
   $env:CXX = 'clang++'
   $env:CGO_CFLAGS = "-O0 -g -IC:\frankenphp\vcpkg_installed\x64-windows\include -IC:\watcher -IC:\php-devel\include -IC:\php-devel\include\main -IC:\php-devel\include\TSRM -IC:\php-devel\include\Zend -IC:\php-devel\include\ext"
   $env:CGO_LDFLAGS = '-LC:\frankenphp\vcpkg_installed\x64-windows\lib -lbrotlienc -LC:\watcher -llibwatcher-c -LC:\php -LC:\php-devel\lib -lphp8ts -lphp8embed'
   ```

9. Chạy bộ kiểm thử:

   ```powershell
   go test -race -ldflags '-extldflags="-fuse-ld=lld"' ./...
   cd caddy
   go test -race -ldflags '-extldflags="-fuse-ld=lld"' -tags nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim ./...
   cd ..
   ```

10. Build tệp nhị phân:

    ```powershell
    cd caddy/frankenphp
    go build -ldflags '-extldflags="-fuse-ld=lld"' -tags nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim
    cd ../..
    ```

## Build Docker image cục bộ

In kế hoạch Bake:

```console
docker buildx bake -f docker-bake.hcl --print
```

Build các FrankenPHP image cho kiến trúc `amd64` cục bộ:

```console
docker buildx bake -f docker-bake.hcl --pull --load --set "*.platform=linux/amd64"
```

Build các FrankenPHP image cho kiến trúc `arm64` cục bộ:

```console
docker buildx bake -f docker-bake.hcl --pull --load --set "*.platform=linux/arm64"
```

Build các FrankenPHP image từ đầu cho cả `arm64` và `amd64` rồi đẩy lên Docker Hub:

```console
docker buildx bake -f docker-bake.hcl --pull --no-cache --push
```

## Gỡ lỗi segmentation fault với bản build tĩnh

1. Tải phiên bản debug của tệp nhị phân FrankenPHP từ GitHub hoặc tạo bản build tĩnh tùy chỉnh kèm debug symbol:

   ```console
   docker buildx bake \
       --load \
       --set static-builder.args.DEBUG_SYMBOLS=1 \
       --set "static-builder.platform=linux/amd64" \
       static-builder
   docker cp $(docker create --name static-builder-musl dunglas/frankenphp:static-builder-musl):/go/src/app/dist/frankenphp-linux-$(uname -m) frankenphp
   ```

2. Thay thế phiên bản `frankenphp` hiện tại bằng tệp thực thi FrankenPHP debug
3. Khởi chạy FrankenPHP như bình thường (hoặc khởi chạy trực tiếp FrankenPHP trong GDB: `gdb --args frankenphp run`)
4. Gắn GDB vào tiến trình đang chạy:

   ```console
   gdb -p `pidof frankenphp`
   ```

5. Nếu cần, nhập `continue` trong shell GDB
6. Tái hiện lỗi khiến FrankenPHP bị sập
7. Nhập `bt` trong shell GDB
8. Sao chép kết quả đầu ra

## Gỡ lỗi segmentation fault trên GitHub Actions

1. Mở `.github/workflows/tests.yml`
2. Bật debug symbol cho PHP

   ```patch
       - uses: shivammathur/setup-php@v2
         # ...
         env:
           phpts: ts
   +       debug: true
   ```

3. Bật `tmate` để kết nối vào container

   ```patch
       - name: Set CGO flags
         run: echo "CGO_CFLAGS=-O0 -g $(php-config --includes)" >> "$GITHUB_ENV"
   +   - run: |
   +       sudo apt install gdb
   +       mkdir -p /home/runner/.config/gdb/
   +       printf "set auto-load safe-path /\nhandle SIG34 nostop noprint pass" > /home/runner/.config/gdb/gdbinit
   +   - uses: mxschmitt/action-tmate@v3
   ```

4. Kết nối vào container
5. Mở `frankenphp.go`
6. Bật `cgosymbolizer`

   ```patch
   -	//_ "github.com/ianlancetaylor/cgosymbolizer"
   +	_ "github.com/ianlancetaylor/cgosymbolizer"
   ```

7. Tải module: `go get`
8. Bên trong container, bạn có thể dùng GDB và các công cụ tương tự:

   ```console
   go test -tags nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim -c -ldflags=-w
   gdb --args frankenphp.test -test.run ^MyTest$
   ```

9. Sau khi sửa xong lỗi, hoàn tác toàn bộ các thay đổi trên

## Thiết lập môi trường phát triển (WSL/Unix)

### Thiết lập ban đầu

Làm theo hướng dẫn [biên dịch từ mã nguồn](https://frankenphp.dev/docs/compile/).
Các bước dưới đây giả định môi trường có cấu trúc sau:

- Go cài đặt tại `/usr/local/go`
- Mã nguồn PHP clone tại `~/php-src`
- PHP được build tại: `/usr/local/bin/php`
- Mã nguồn FrankenPHP clone tại `~/frankenphp`

### Thiết lập CLion để phát triển cầu nối CGO / mã nguồn PHP

1. Cài đặt CLion (trên hệ điều hành host)

   - Tải xuống từ [JetBrains](https://www.jetbrains.com/clion/download/)
   - Khởi chạy (nếu trên Windows, chạy trong WSL):

     ```bash
     clion &>/dev/null
     ```

2. Mở dự án trong CLion

   - Mở CLion → Open → Chọn thư mục `~/frankenphp`
   - Thêm chuỗi build: Settings → Build, Execution, Deployment → Custom Build Targets
   - Chọn một Build Target bất kỳ, trong mục `Build` thiết lập một External Tool (ví dụ đặt tên là `go build`)
   - Tạo một script bọc (wrapper script) để biên dịch frankenphp, đặt tên là `go_compile_frankenphp.sh`

   ```bash
   CGO_CFLAGS="-O0 -g" ./go.sh
   ```

   - Ở mục Program, chọn `go_compile_frankenphp.sh`
   - Để trống mục Arguments
   - Working Directory: `~/frankenphp/caddy/frankenphp`

3. Cấu hình Run Targets

   - Vào Run → Edit Configurations
   - Tạo mới:
     - frankenphp:
       - Type: Native Application
       - Target: chọn target `go build` bạn vừa tạo
       - Executable: `~/frankenphp/caddy/frankenphp/frankenphp`
       - Arguments: các tham số bạn muốn dùng khi chạy frankenphp, ví dụ `php-cli test.php`

4. Gỡ lỗi tệp Go từ CLion

   - Nhấp chuột phải vào một tệp \*.go trong khung Project bên trái
   - Chọn Override file type → C/C++

   Bây giờ bạn có thể đặt breakpoint trong các tệp C, C++ và Go.
   Để bật tô màu cú pháp (syntax highlighting) cho các import từ `php-src`, bạn có thể cần khai báo đường dẫn include cho CLion. Tạo tệp
   `compile_flags.txt` trong `~/frankenphp` với nội dung sau:

   ```gcc
   -I/usr/local/include/php
   -I/usr/local/include/php/Zend
   -I/usr/local/include/php/main
   -I/usr/local/include/php/TSRM
   ```

---

### Thiết lập GoLand để phát triển FrankenPHP

Dùng GoLand cho công việc phát triển Go chính, tuy nhiên trình gỡ lỗi của GoLand không thể gỡ lỗi mã C.

1. Cài đặt GoLand (trên hệ điều hành host)

   - Tải xuống từ [JetBrains](https://www.jetbrains.com/go/download/)

     ```bash
     goland &>/dev/null
     ```

2. Mở trong GoLand

   - Khởi chạy GoLand → Open → Chọn thư mục `~/frankenphp`

---

### Cấu hình Go

- Chọn Go Build
  - Name `frankenphp`
  - Run kind: Directory
- Directory: `~/frankenphp/caddy/frankenphp`
- Output directory: `~/frankenphp/caddy/frankenphp`
- Working directory: `~/frankenphp/caddy/frankenphp`
- Environment (điều chỉnh theo kết quả lệnh `$(php-config ...)` trên máy bạn):
  `CGO_CFLAGS=-O0 -g -I/usr/local/include/php -I/usr/local/include/php/main -I/usr/local/include/php/TSRM -I/usr/local/include/php/Zend -I/usr/local/include/php/ext -I/usr/local/include/php/ext/date/lib;CGO_LDFLAGS=-lm -lpthread -lsqlite3 -lxml2 -lbrotlienc -lbrotlidec -lbrotlicommon -lwatcher`
- Go tool arguments: `-tags=nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim`
- Program arguments: ví dụ `php-cli -i`

Để gỡ lỗi tệp C từ GoLand

- Nhấp chuột phải vào một tệp \*.c trong khung Project bên trái
- Chọn Override file type → Go

Bây giờ bạn có thể đặt breakpoint trong các tệp C, C++ và Go.

---

### Thiết lập GoLand trên Windows

1. Làm theo [mục Phát triển trên Windows](#phát-triển-trên-windows)

2. Cài đặt GoLand

   - Tải xuống từ [JetBrains](https://www.jetbrains.com/go/download/)
   - Khởi chạy GoLand

3. Mở trong GoLand

   - Chọn **Open** → Chọn thư mục bạn đã clone `frankenphp`

4. Cấu hình Go Build

   - Vào **Run** → **Edit Configurations**
   - Nhấn **+** và chọn **Go Build**
   - Name: `frankenphp`
   - Run kind: **Directory**
   - Directory: `.\caddy\frankenphp`
   - Output directory: `.\caddy\frankenphp`
   - Working directory: `.\caddy\frankenphp`
   - Go tool arguments: `-tags=nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim`
   - Environment variables: xem [mục Phát triển trên Windows](#phát-triển-trên-windows)
   - Program arguments: ví dụ `php-server`

---

### Lưu ý về gỡ lỗi và tích hợp

- Dùng CLion để gỡ lỗi phần nội bộ của PHP và mã cầu nối `cgo`
- Dùng GoLand cho công việc phát triển và gỡ lỗi Go chính
- Có thể thêm FrankenPHP làm cấu hình chạy trong CLion để gỡ lỗi đồng nhất cả C/Go nếu cần, nhưng tính năng tô màu cú pháp sẽ không hoạt động trong tệp Go

## Tài nguyên phát triển khác

- [Nhúng PHP trong uWSGI](https://github.com/unbit/uwsgi/blob/master/plugins/php/php_plugin.c)
- [Nhúng PHP trong NGINX Unit](https://github.com/nginx/unit/blob/master/src/nxt_php_sapi.c)
- [Nhúng PHP trong Go (go-php)](https://github.com/deuill/go-php)
- [Nhúng PHP trong Go (GoEmPHP)](https://github.com/mikespook/goemphp)
- [Nhúng PHP trong C++](https://gist.github.com/paresy/3cbd4c6a469511ac7479aa0e7c42fea7)
- [Extending and Embedding PHP của Sara Golemon](https://books.google.fr/books?id=zMbGvK17_tYC&pg=PA254&lpg=PA254#v=onepage&q&f=false)
- [What the heck is TSRMLS_CC, anyway?](http://blog.golemon.com/2006/06/what-heck-is-tsrmlscc-anyway.html)
- [SDL bindings](https://pkg.go.dev/github.com/veandco/go-sdl2@v0.4.21/sdl#Main)

## Tài nguyên liên quan đến Docker

- [Định nghĩa tệp Bake](https://docs.docker.com/build/customize/bake/file-definition/)
- [`docker buildx build`](https://docs.docker.com/engine/reference/commandline/buildx_build/)

## Lệnh hữu ích

```console
apk add strace util-linux gdb
strace -e 'trace=!futex,epoll_ctl,epoll_pwait,tgkill,rt_sigreturn' -p 1
```

## Dịch tài liệu

Để dịch tài liệu và trang web sang một ngôn ngữ mới,
hãy làm theo các bước sau:

1. Tạo một thư mục mới đặt tên theo mã ISO 2 ký tự của ngôn ngữ đó bên trong thư mục `docs/` của repository này
2. Sao chép tất cả các tệp `.md` ở thư mục gốc của `docs/` vào thư mục mới (luôn dùng bản tiếng Anh làm nguồn dịch vì bản tiếng Anh luôn được cập nhật mới nhất)
3. Sao chép tệp `README.md` và `CONTRIBUTING.md` từ thư mục gốc của repository vào thư mục mới
4. Dịch nội dung các tệp nhưng không đổi tên tệp, đồng thời không dịch các chuỗi bắt đầu bằng `> [!` (đây là cú pháp đặc biệt của GitHub)
5. Tạo một Pull Request chứa bản dịch
6. Trong [repository của trang web](https://github.com/dunglas/frankenphp-website/tree/main), sao chép và dịch các tệp dịch thuật trong các thư mục `content/`, `data/` và `i18n/`
7. Dịch các giá trị trong tệp YAML đã tạo
8. Mở một Pull Request trên repository của trang web
