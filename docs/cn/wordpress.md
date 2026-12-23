---
title: 使用 FrankenPHP 运行 WordPress（HTTPS、HTTP/3、热重载）
description: 如何使用 FrankenPHP 运行 WordPress，包括最小安装、生产环境 Caddyfile，以及通过 Mercure 启用热重载。
---

# WordPress

使用 FrankenPHP 运行 [WordPress](https://wordpress.org/)，即可享受支持自动 HTTPS、HTTP/3 和 Zstandard 压缩的现代高性能技术栈。

## 使用 FrankenPHP 安装 WordPress

1. [下载 WordPress](https://wordpress.org/download/)
2. 解压 ZIP 压缩包，并在解压后的目录中打开终端
3. 运行：

   ```console
   frankenphp php-server
   ```

4. 访问 `http://localhost/wp-admin/` 并按照安装说明进行操作
5. 尽情享受吧！

对于可用于生产环境的设置，建议使用 `frankenphp run` 并搭配如下所示的 `Caddyfile`：

```caddyfile
example.com

php_server
encode zstd br gzip
log
```

## WordPress 的热重载

要在 WordPress 中使用[热重载](hot-reload.md)功能，请启用 [Mercure](mercure.md)，并在 `Caddyfile` 中将 `hot_reload` 子指令添加到 `php_server` 指令：

```caddyfile
localhost

mercure {
    anonymous
}

php_server {
    hot_reload
}
```

然后，在 WordPress 主题的 `functions.php` 文件中添加加载 JavaScript 库所需的代码：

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

最后，从 WordPress 根目录运行 `frankenphp run`。
