---
title: Chạy WordPress với FrankenPHP (HTTPS, HTTP/3, hot reload)
description: Hướng dẫn chạy WordPress với FrankenPHP, bao gồm cài đặt tối giản, Caddyfile cho production và bật hot reload qua Mercure.
---

# WordPress

Chạy [WordPress](https://wordpress.org/) với FrankenPHP để tận hưởng một kiến trúc hiện đại, hiệu năng cao cùng HTTPS tự động, HTTP/3 và nén Zstandard.

## Cài đặt WordPress với FrankenPHP

1. [Tải xuống WordPress](https://wordpress.org/download/)
2. Giải nén tệp ZIP và mở terminal trong thư mục vừa giải nén
3. Chạy lệnh:

   ```console
   frankenphp php-server
   ```

4. Truy cập `http://localhost/wp-admin/` và làm theo hướng dẫn cài đặt
5. Trải nghiệm!

Cho môi trường production, hãy ưu tiên sử dụng `frankenphp run` kèm một `Caddyfile` tương tự như sau:

```caddyfile
example.com

php_server
encode zstd br gzip
log
```

## Hot reload cho WordPress

Để dùng tính năng [hot reload](hot-reload.md) với WordPress, hãy bật [Mercure](mercure.md) và thêm chỉ thị con `hot_reload` vào chỉ thị `php_server` trong `Caddyfile`:

```caddyfile
localhost

mercure {
    anonymous
}

php_server {
    hot_reload
}
```

Sau đó, thêm đoạn mã nạp các thư viện JavaScript vào tệp `functions.php` trong giao diện (theme) WordPress của bạn:

```php
// wp-content/themes/<your-theme>/functions.php
function hot_reload() {
    ?>
    <?php if (isset($_SERVER['FRANKENPHP_HOT_RELOAD'])): ?>
        <meta name="frankenphp-hot-reload:url" content="<?=$_SERVER['FRANKENPHP_HOT_RELOAD']?>">
        <script src="https://cdn.jsdelivr.net/npm/idiomorph/dist/idiomorph.min.js"></script>
        <script src="https://cdn.jsdelivr.net/npm/frankenphp-hot-reload/+esm" type="module"></script>
    <?php endif ?>
    <?php
}
add_action('wp_head', 'hot_reload');
```

Cuối cùng, chạy `frankenphp run` từ thư mục gốc WordPress.
