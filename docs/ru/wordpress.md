---
title: Запуск WordPress с FrankenPHP (HTTPS, HTTP/3, горячая перезагрузка)
description: Как запустить WordPress с FrankenPHP, включая минимальную установку, Caddyfile для продакшена и включение горячей перезагрузки через Mercure.
---

# WordPress

Запускайте [WordPress](https://wordpress.org/) с FrankenPHP, чтобы получить современный высокопроизводительный стек с автоматическим HTTPS, HTTP/3 и сжатием Zstandard.

## Установка WordPress с FrankenPHP

1. [Скачайте WordPress](https://wordpress.org/download/)
2. Распакуйте ZIP-архив и откройте терминал в распакованной директории
3. Выполните:

   ```console
   frankenphp php-server
   ```

4. Перейдите на `http://localhost/wp-admin/` и следуйте инструкциям по установке
5. Наслаждайтесь!

Для конфигурации, готовой к продакшену, предпочтительно использовать `frankenphp run` с таким `Caddyfile`:

```caddyfile
example.com

php_server
encode zstd br gzip
log
```

## Горячая перезагрузка для WordPress

Чтобы использовать [горячую перезагрузку](hot-reload.md) с WordPress, включите [Mercure](mercure.md) и добавьте поддирективу `hot_reload` в директиву `php_server` в вашем `Caddyfile`:

```caddyfile
localhost

mercure {
    anonymous
}

php_server {
    hot_reload
}
```

Затем добавьте код, необходимый для загрузки JavaScript-библиотек, в файл `functions.php` вашей темы WordPress:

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

Наконец, выполните `frankenphp run` из корневой директории WordPress.
