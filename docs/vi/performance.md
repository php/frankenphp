---
title: Hướng dẫn tối ưu hóa hiệu năng FrankenPHP
description: Tinh chỉnh FrankenPHP để đạt thông lượng cao hơn và độ trễ thấp hơn thông qua số lượng thread, chế độ worker, glibc so với musl, Go runtime, OPcache và các tùy chọn Caddyfile.
---

# Hiệu năng

Mặc định, FrankenPHP hướng tới sự cân bằng hợp lý giữa hiệu năng và tính dễ sử dụng.
Tuy nhiên, bạn có thể cải thiện hiệu năng lên đáng kể bằng các cấu hình phù hợp.

## Tinh chỉnh số lượng thread và worker của FrankenPHP

Mặc định, FrankenPHP khởi chạy số lượng thread và worker (trong chế độ worker) gấp 2 lần số nhân CPU khả dụng.

Giá trị tối ưu phụ thuộc rất lớn vào cách viết ứng dụng, tác vụ ứng dụng thực hiện và phần cứng của bạn.
Chúng tôi khuyến nghị mạnh mẽ việc điều chỉnh các giá trị này. Để hệ thống ổn định nhất, nên đảm bảo `max_threads` x `memory_limit` < `available_memory`, vì `max_threads` giới hạn toàn bộ số thread mà tiến trình chạy.

Để tìm ra con số phù hợp, cách tốt nhất là chạy kiểm thử chịu tải (load test) mô phỏng lưu lượng thực tế.
[k6](https://k6.io) và [Gatling](https://gatling.io) là các công cụ rất phù hợp cho việc này.

Để cấu hình số lượng thread, dùng tùy chọn `num_threads` trong chỉ thị toàn cục `frankenphp`.

Để thay đổi số lượng worker, dùng tùy chọn `num` trong mục `worker` của chỉ thị `frankenphp`.

`num_threads` tính số thread xử lý các request không có worker phục vụ, còn số thread của worker được cấp phát thêm riêng bên trên con số đó, nên việc cấp thêm thread cho worker sẽ không bao giờ lấy bớt năng lực của phần còn lại của trang web. `max_threads` giới hạn toàn bộ tiến trình bao gồm cả worker, và đây cũng là mức trần mà cơ chế ước lượng bộ nhớ của `auto` áp dụng. Log khởi động sẽ báo cáo tổng số lượng cụ thể thông qua hai trường `total_threads` và `worker_threads`.

### `max_threads`

Dù biết trước chính xác lưu lượng truy cập luôn là điều lý tưởng, các ứng dụng thực tế thường khó đoán định hơn.
Tùy chọn [cấu hình](config.md#cấu-hình-caddyfile) `max_threads` cho phép FrankenPHP tự động tạo thêm thread trong quá trình chạy tới giới hạn đã định.
`max_threads` giúp bạn xác định số lượng thread cần thiết cho lưu lượng thực tế và giúp máy chủ chịu đựng tốt hơn khi độ trễ tăng đột biến.
Nếu đặt là `auto`, giới hạn sẽ được ước tính dựa trên `memory_limit` trong tệp `php.ini` của bạn. Nếu không thể ước tính,
`auto` sẽ mặc định gấp đôi số thread khởi chạy lúc khởi động. Lưu ý rằng `auto` có thể ước tính thấp hơn đáng kể so với số thread thực sự cần thiết.
`max_threads` tương tự như [pm.max_children](https://www.php.net/manual/install.fpm.configuration.php#pm.max-children) của PHP-FPM. Điểm khác biệt chính là FrankenPHP dùng thread thay vì
tiến trình (process) và tự động điều phối chúng giữa các script worker khác nhau và chế độ cổ điển khi cần.

## Chế độ worker để đạt thông lượng cao hơn

Bật [chế độ worker của FrankenPHP](worker.md) giúp cải thiện hiệu năng vượt bậc,
nhưng ứng dụng của bạn phải được điều chỉnh để tương thích với chế độ này:
bạn cần tạo một script worker và đảm bảo ứng dụng không bị rò rỉ bộ nhớ.

## Tránh dùng musl trên production: ưu tiên bản build glibc

Biến thể Alpine Linux của Docker image chính thức và các tệp nhị phân mặc định do chúng tôi cung cấp đều sử dụng [musl libc](https://musl.libc.org).

PHP được ghi nhận là [chạy chậm hơn](https://gitlab.alpinelinux.org/alpine/aports/-/issues/14381) khi dùng thư viện C thay thế này so với thư viện GNU truyền thống,
đặc biệt khi biên dịch ở chế độ ZTS (thread-safe), vốn là yêu cầu bắt buộc của FrankenPHP. Mức chênh lệch có thể rất lớn trong môi trường đa thread cao.

Ngoài ra, [một số lỗi chỉ xảy ra khi sử dụng musl](https://github.com/php/php-src/issues?q=sort%3Aupdated-desc+is%3Aissue+is%3Aopen+label%3ABug+musl).

Trong môi trường production, chúng tôi khuyến nghị sử dụng FrankenPHP liên kết với glibc, được biên dịch với mức tối ưu phù hợp.

Bạn có thể làm điều này bằng cách sử dụng các Docker image Debian, dùng [các gói .deb, .rpm hoặc .apk của nhóm duy trì](https://pkgs.henderkes.com), hoặc [tự biên dịch FrankenPHP từ mã nguồn](compile.md).

Nếu cần container gọn nhẹ hoặc bảo mật cao hơn, bạn nên cân nhắc [image Debian tăng cường bảo mật (hardened)](docker.md#tăng-cường-bảo-mật-image-hardening) thay vì Alpine.

## Cấu hình Go runtime cho FrankenPHP

FrankenPHP được viết bằng Go.

Nhìn chung, Go runtime không đòi hỏi cấu hình đặc biệt, nhưng trong một số tình huống nhất định,
các thiết lập chuyên biệt sẽ giúp cải thiện hiệu năng.

Bạn nên đặt biến môi trường `GODEBUG` thành `cgocheck=0` (đã là mặc định trong các Docker image FrankenPHP).

Nếu chạy FrankenPHP trong container (Docker, Kubernetes, LXC...) có giới hạn bộ nhớ,
hãy đặt biến môi trường `GOMEMLIMIT` bằng mức bộ nhớ khả dụng của container.

Để biết thêm chi tiết, hãy [đọc tài liệu tham khảo về các biến môi trường của Go runtime](https://pkg.go.dev/runtime#hdr-Environment_Variables) nhằm khai thác tối đa hiệu quả runtime.

## `file_server`

Mặc định, chỉ thị `php_server` tự động thiết lập một file server để
phục vụ các tệp tĩnh (tài nguyên) nằm trong thư mục gốc.

Tính năng này rất tiện lợi nhưng đi kèm một chút chi phí xử lý.
Để tắt tính năng này, sử dụng cấu hình sau:

```caddyfile
php_server {
    file_server off
}
```

## `try_files`

Bên cạnh tệp tĩnh và tệp PHP, `php_server` cũng sẽ thử phục vụ tệp index của ứng dụng
và tệp index thư mục (`/path/` -> `/path/index.php`). Nếu bạn không cần tự động tìm index của thư mục,
bạn có thể tắt bằng cách khai báo tường minh `try_files` như sau:

```caddyfile
php_server {
    try_files {path} index.php
    root /root/to/your/app # khai báo tường minh root tại đây giúp bộ nhớ đệm hoạt động tốt hơn
}
```

Cách này có thể giảm đáng kể số lượng thao tác truy cập tệp không cần thiết.
Cấu hình tương đương cho chế độ worker như sau:

```caddyfile
route {
    php_server { # dùng "php" thay vì "php_server" nếu bạn hoàn toàn không cần file server
        root /root/to/your/app
        worker /path/to/worker.php {
            match * # gửi trực tiếp mọi request tới worker
        }
    }
}
```

Một hướng tiếp cận khác với 0 thao tác truy cập hệ thống tệp dư thừa là dùng chỉ thị `php` và tách riêng
tệp tĩnh với PHP theo đường dẫn. Cách này rất hiệu quả nếu toàn bộ ứng dụng của bạn đi qua một tệp đầu vào (entry file) duy nhất.
Một [cấu hình](config.md#cấu-hình-caddyfile) mẫu phục vụ tệp tĩnh dưới thư mục `/assets` có thể trông như sau:

```caddyfile
# Caddyfile: tách tài nguyên tĩnh và request PHP để bỏ qua thao tác tra cứu hệ thống tệp
route {
    @assets {
        path /assets/*
    }

    # mọi đường dẫn dưới /assets do file server xử lý
    file_server @assets {
        root /root/to/your/app
    }

    # mọi thứ không thuộc /assets đều do tệp index hoặc worker PHP xử lý
    rewrite index.php
    php {
        root /root/to/your/app # khai báo tường minh root tại đây giúp bộ nhớ đệm hoạt động tốt hơn
    }
}
```

## Tránh dùng placeholder trong Caddyfile ở các đường dẫn nóng (hot paths)

Bạn có thể dùng [placeholder](https://caddyserver.com/docs/conventions#placeholders) trong các chỉ thị `root` và `env`.
Tuy nhiên, điều này ngăn cản việc lưu đệm (cache) các giá trị đó và gây ra tổn hao hiệu năng đáng kể.

Nếu có thể, hãy tránh sử dụng placeholder bên trong các chỉ thị này.

## `resolve_root_symlink`

Mặc định, nếu thư mục gốc phục vụ web (document root) là một liên kết tượng trưng (symbolic link), FrankenPHP sẽ tự động phân giải nó (điều này cần thiết để PHP hoạt động đúng).
Nếu document root không phải là symlink, bạn có thể tắt tính năng này:

```caddyfile
php_server {
    resolve_root_symlink false
}
```

Thiết lập này sẽ cải thiện hiệu năng nếu chỉ thị `root` chứa [placeholder](https://caddyserver.com/docs/conventions#placeholders).
Trong các trường hợp khác, mức cải thiện là không đáng kể.

## Hiệu năng ghi log của FrankenPHP

Ghi log hiển nhiên là rất hữu ích, nhưng về bản chất,
nó đòi hỏi thao tác I/O và cấp phát bộ nhớ, làm giảm đáng kể hiệu năng.
Hãy đảm bảo bạn [thiết lập mức độ ghi log](https://caddyserver.com/docs/caddyfile/options#log) phù hợp
và chỉ ghi lại những gì thực sự cần thiết.

## Tinh chỉnh hiệu năng PHP cho FrankenPHP

FrankenPHP sử dụng trình thông dịch PHP chính thức.
Mọi kỹ thuật tối ưu hiệu năng PHP thông thường đều áp dụng được với FrankenPHP.

Cụ thể:

- kiểm tra [OPcache](https://www.php.net/manual/book.opcache.php) đã được cài đặt, bật và cấu hình đúng
- bật [tối ưu hóa autoloader của Composer](https://getcomposer.org/doc/articles/autoloader-optimization.md)
- đảm bảo bộ nhớ đệm `realpath` đủ lớn cho nhu cầu của ứng dụng
- sử dụng [preloading](https://www.php.net/manual/opcache.preloading.php)

Để biết thêm chi tiết, hãy đọc [tài liệu tối ưu hóa hiệu năng của Symfony](https://symfony.com/doc/current/performance.html)
(hầu hết các mẹo đều hữu ích ngay cả khi bạn không dùng Symfony).

## Chia tách thread pool của FrankenPHP cho các endpoint chạy chậm

Ứng dụng thường phải tương tác với các dịch vụ bên ngoài chạy chậm, chẳng hạn một
API thiếu ổn định khi tải cao hoặc thường xuyên mất hơn 10 giây để phản hồi.
Trong trường hợp đó, việc tách thread pool để tạo các pool riêng cho các endpoint "chậm" sẽ rất hữu ích.
Cách này ngăn các endpoint chậm chiếm hết toàn bộ tài nguyên/thread của máy chủ và
giới hạn mức độ đồng thời của các request gọi tới endpoint chậm, tương tự như một
connection pool.

```caddyfile
# Caddyfile: thread pool FrankenPHP riêng biệt cho các endpoint chạy chậm
example.com {
    php_server {
        root /app/public # thư mục gốc của ứng dụng
        worker index.php {
            match /slow-endpoint/* # mọi request có đường dẫn /slow-endpoint/* do thread pool này xử lý
            num 1 # tối thiểu 1 thread cho các request khớp /slow-endpoint/*
            max_threads 20 # cho phép mở rộng tối đa 20 thread cho /slow-endpoint/* khi cần
        }
        worker index.php {
            match * # mọi request khác được xử lý riêng biệt
            num 1 # tối thiểu 1 thread cho các request khác, ngay cả khi endpoint chậm bị treo
            max_threads 20 # cho phép mở rộng tối đa 20 thread cho các request khác khi cần
        }
    }
}
```

Nhìn chung, bạn cũng nên xử lý bất đồng bộ các endpoint quá chậm thông qua các cơ chế phù hợp như hàng đợi thông điệp (message queue).
