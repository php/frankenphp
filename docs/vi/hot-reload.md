---
title: Hot reload trong FrankenPHP cho PHP, template và tài nguyên frontend
description: Sử dụng hot reload của FrankenPHP để cập nhật mã PHP, template và tài nguyên frontend trên trình duyệt mà không cần tải lại thủ công, hỗ trợ tùy chọn biến đổi DOM (DOM morphing) qua Idiomorph.
---

# Hot reload

FrankenPHP tích hợp sẵn tính năng **hot reload** nhằm cải thiện vượt bậc trải nghiệm của lập trình viên.

![Hot Reload](../hot-reload.png)

Tính năng này mang lại quy trình làm việc tương tự **Hot Module Replacement (HMR)** trong các công cụ JavaScript hiện đại như Vite hay webpack.
Thay vì phải tải lại trình duyệt thủ công sau mỗi lần chỉnh sửa tệp (mã PHP, template, tệp JavaScript và CSS...),
FrankenPHP tự động cập nhật nội dung trang theo thời gian thực.

Hot Reload hoạt động gốc với WordPress, Laravel, Symfony và bất kỳ ứng dụng hay framework PHP nào khác.

Khi được bật, FrankenPHP sẽ theo dõi các thay đổi trên hệ thống tệp trong thư mục làm việc hiện tại.
Mỗi khi có tệp bị chỉnh sửa, nó sẽ đẩy một bản cập nhật [Mercure](mercure.md) tới trình duyệt.

Tùy vào cấu hình của bạn, trình duyệt sẽ thực hiện một trong hai cách sau:

- **Biến đổi DOM (Morph the DOM)** (giữ nguyên vị trí cuộn trang và trạng thái các ô nhập liệu) nếu [Idiomorph](https://github.com/bigskysoftware/idiomorph) được nạp.
- **Tải lại trang** (live reload thông thường) nếu không có Idiomorph.

## Bật hot reload của FrankenPHP

Để bật hot reload, hãy bật Mercure trước, sau đó thêm chỉ thị con `hot_reload` vào chỉ thị `php_server` trong `Caddyfile` của bạn.

> [!WARNING]
>
> Tính năng này chỉ dành cho **môi trường phát triển**.
> Không bật `hot_reload` trên môi trường production, vì tính năng này không an toàn (làm lộ thông tin nội bộ nhạy cảm) và làm chậm ứng dụng.

```caddyfile
localhost

mercure {
    anonymous
}

root public/
php_server {
    hot_reload
}
```

Mặc định, FrankenPHP sẽ theo dõi toàn bộ các tệp trong thư mục làm việc hiện tại khớp với mẫu glob sau: `./**/*.{css,env,gif,htm,html,jpg,jpeg,js,mjs,php,png,svg,twig,webp,xml,yaml,yml}`

Khi hot reload được bật, `opcache.revalidate_freq` mặc định được đặt bằng `0` để OPcache kiểm tra ở mọi request xem script có thay đổi hay không.
Nếu bạn thiết lập giá trị này trong `php.ini` hoặc qua chỉ thị `php_ini` thì giá trị đó sẽ được ưu tiên.

Bạn có thể chỉ định tường minh danh sách tệp cần theo dõi bằng cú pháp glob:

```caddyfile
localhost

mercure {
    anonymous
}

root public/
php_server {
    hot_reload src/**/*{.php,.js} config/**/*.yaml
}
```

Sử dụng dạng đầy đủ của `hot_reload` để chỉ định Mercure topic cần dùng cũng như các thư mục hoặc tệp cần theo dõi:

```caddyfile
localhost

mercure {
    anonymous
}

root public/
php_server {
    hot_reload {
        topic hot-reload-topic
        watch src/**/*.php
        watch assets/**/*.{ts,json}
        watch templates/
        watch public/css/
    }
}
```

## Tích hợp phía client cho hot reload của FrankenPHP

Trong khi máy chủ phát hiện các thay đổi, trình duyệt cần đăng ký lắng nghe các sự kiện này để cập nhật trang.
FrankenPHP cung cấp URL của Mercure hub để đăng ký nhận thay đổi tệp thông qua biến môi trường `$_SERVER['FRANKENPHP_HOT_RELOAD']`.

Một thư viện JavaScript tiện ích, [frankenphp-hot-reload](https://www.npmjs.com/package/frankenphp-hot-reload), cũng được cung cấp sẵn để xử lý logic phía client.
Để sử dụng, hãy thêm đoạn mã sau vào layout chính của bạn:

```php
<!DOCTYPE html>
<title>FrankenPHP Hot Reload</title>
<?php if (isset($_SERVER['FRANKENPHP_HOT_RELOAD'])): ?>
<meta name="frankenphp-hot-reload:url" content="<?=$_SERVER['FRANKENPHP_HOT_RELOAD']?>">
<script src="https://cdn.jsdelivr.net/npm/idiomorph/dist/idiomorph.min.js"></script>
<script src="https://cdn.jsdelivr.net/npm/frankenphp-hot-reload/+esm" type="module"></script>
<?php endif ?>
```

Thư viện sẽ tự động đăng ký với Mercure hub, tải lại URL hiện tại ở chế độ nền khi phát hiện thay đổi tệp và cập nhật DOM (DOM morphing).
Thư viện có sẵn dưới dạng gói [npm](https://www.npmjs.com/package/frankenphp-hot-reload) và trên [GitHub](https://github.com/dunglas/frankenphp-hot-reload).

Ngoài ra, bạn có thể tự triển khai logic phía client bằng cách đăng ký trực tiếp với Mercure hub thông qua lớp JavaScript gốc `EventSource`.

### Bảo toàn các nút DOM hiện có

Trong một số trường hợp đặc biệt, chẳng hạn khi dùng các công cụ phát triển [như thanh công cụ gỡ lỗi web của Symfony](https://github.com/symfony/symfony/pull/62970),
bạn có thể muốn giữ nguyên một số nút DOM cụ thể.
Để làm điều đó, hãy thêm thuộc tính `data-frankenphp-hot-reload-preserve` vào phần tử HTML tương ứng:

```html
<div data-frankenphp-hot-reload-preserve><!-- Thanh gỡ lỗi của tôi --></div>
```

## Hot reload cùng chế độ worker của FrankenPHP

Nếu bạn đang chạy ứng dụng ở [chế độ worker](https://frankenphp.dev/docs/worker/), script ứng dụng sẽ luôn nằm trong bộ nhớ.
Điều này nghĩa là các thay đổi trong mã PHP sẽ chưa được phản ánh ngay lập tức, kể cả khi trình duyệt tải lại trang.

Để có trải nghiệm phát triển tốt nhất, bạn nên kết hợp `hot_reload` với [chỉ thị con `watch` trong chỉ thị `worker`](config.md#theo-dõi-thay-đổi-tệp).

- `hot_reload`: làm mới **trình duyệt** khi tệp thay đổi
- `worker.watch`: khởi động lại worker khi tệp thay đổi

```caddyfile
# Caddyfile: kết hợp hot reload của FrankenPHP với worker watch cho quy trình phát triển trọn vẹn
localhost

mercure {
    anonymous
}

root public/
php_server {
    hot_reload
    worker {
        file /path/to/my_worker.php
        watch
    }
}
```

## Cơ chế hoạt động của hot reload trong FrankenPHP

1. **Theo dõi (Watch)**: FrankenPHP giám sát hệ thống tệp để phát hiện chỉnh sửa thông qua [thư viện `e-dant/watcher`](https://github.com/e-dant/watcher) ở tầng dưới (chúng tôi đã đóng góp Go binding cho thư viện này).
2. **Khởi động lại (Chế độ worker)**: nếu `watch` được bật trong cấu hình worker, PHP worker sẽ được khởi động lại để nạp mã mới.
3. **Đẩy sự kiện (Push)**: một payload JSON chứa danh sách các tệp vừa thay đổi được gửi tới [Mercure hub](https://mercure.rocks) tích hợp sẵn.
4. **Nhận sự kiện (Receive)**: Trình duyệt đang lắng nghe qua thư viện JavaScript sẽ nhận được sự kiện Mercure.
5. **Cập nhật (Update)**:

- Nếu phát hiện có **Idiomorph**, thư viện sẽ tải nội dung mới và thực hiện DOM morphing lên HTML hiện tại để khớp với trạng thái mới, áp dụng thay đổi tức thì mà không mất trạng thái.
- Ngược lại, `window.location.reload()` sẽ được gọi để tải lại trang.
