---
title: FrankenPHPでWordPressを実行する（HTTPS、HTTP/3、ホットリロード）
description: FrankenPHPでWordPressを実行する方法。最小限のインストール、本番環境用のCaddyfile、Mercureによるホットリロードの有効化を扱います。
---

# WordPress

FrankenPHPで[WordPress](https://wordpress.org/)を実行すると、自動HTTPS、HTTP/3、Zstandard圧縮を備えたモダンで高性能なスタックを利用できます。

## FrankenPHPでWordPressをインストールする

1. [WordPressをダウンロード](https://wordpress.org/download/)します
2. ZIPアーカイブを展開し、展開したディレクトリでターミナルを開きます
3. 以下を実行します：

   ```console
   frankenphp php-server
   ```

4. `http://localhost/wp-admin/`にアクセスし、インストール手順に従います
5. お楽しみください！

本番環境向けのセットアップでは、以下のような`Caddyfile`とともに`frankenphp run`を使用することをお勧めします：

```caddyfile
example.com

php_server
encode zstd br gzip
log
```

## WordPressのホットリロード

WordPressで[ホットリロード](hot-reload.md)機能を使用するには、[Mercure](mercure.md)を有効にし、`Caddyfile`の`php_server`ディレクティブに`hot_reload`サブディレクティブを追加します：

```caddyfile
localhost

mercure {
    anonymous
}

php_server {
    hot_reload
}
```

次に、JavaScriptライブラリをロードするために必要なコードを、WordPressテーマの`functions.php`ファイルに追加します：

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

最後に、WordPressのルートディレクトリから`frankenphp run`を実行します。
