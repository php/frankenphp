---
title: FrankenPHPでSymfonyを実行する（Docker、ワーカーモード、ホットリロード）
description: Symfony Docker、ローカルインストール、ワーカーモード、ホットリロード、AssetMapper、X-Sendfileを使用して、SymfonyアプリケーションをFrankenPHPで実行する方法。
---

# Symfony

## Symfony DockerでSymfonyを実行する

[Symfony](https://symfony.com)プロジェクトには、FrankenPHPの作者がメンテナンスする公式のSymfony Dockerセットアップである[Symfony Docker](https://github.com/dunglas/symfony-docker)の使用をお勧めします。FrankenPHP、自動HTTPS、HTTP/2、HTTP/3、ワーカーモードのサポートを標準で備えた、Dockerベースの完全な環境を提供します。

## FrankenPHPでSymfonyをローカルにインストールする

または、ローカルマシンでFrankenPHPを使用してSymfonyプロジェクトを実行することもできます：

1. [FrankenPHPをインストール](../#はじめに)します
2. Symfonyプロジェクトのルートディレクトリに`Caddyfile`という名前のファイルを作成し、以下の設定を追加します：

   ```caddyfile
   # Caddyfile
   # サーバーのドメイン名
   localhost

   root public/
   php_server {
   	# ディレクトリインデックスの検索をスキップします。Symfonyはすべてをindex.php経由でルーティングします
   	try_files {path} index.php
   	# オプション: パフォーマンス向上のためワーカーモードを有効にする
   	worker ./public/index.php
   }
   ```

   さらなる最適化については、[パフォーマンスのドキュメント](performance.md)を参照してください。

3. SymfonyプロジェクトのルートディレクトリからFrankenPHPを起動します：`frankenphp run`

## FrankenPHPでのSymfonyワーカーモード

Symfony 7.4以降、FrankenPHPのワーカーモードはネイティブにサポートされています。

それより古いバージョンでは、[PHP Runtime](https://github.com/php-runtime/runtime)のFrankenPHPパッケージをインストールしてください：

```console
composer require runtime/frankenphp-symfony
```

FrankenPHP Symfony Runtimeを使用するように`APP_RUNTIME`環境変数を定義して、アプリケーションサーバーを起動します：

```console
docker run \
    -e FRANKENPHP_CONFIG="worker ./public/index.php" \
    -e APP_RUNTIME=Runtime\\FrankenPhpSymfony\\Runtime \
    -v $PWD:/app \
    -p 80:80 -p 443:443 -p 443:443/udp \
    dunglas/frankenphp
```

詳しくは[ワーカーモード](worker.md)をご覧ください。

### ワーカー互換性の監査

[Igor PHP](https://github.com/igor-php/igor-php)は、本番環境で問題になる前にSymfonyプロジェクトの状態リークを検出する静的リンターです。`ResetInterface`を実装していないサービス、リセットされないステートフルなプロパティ、変更可能なローカル静的変数、`exit()`/`die()`の呼び出し、スーパーグローバルへの書き込みを検出します。アプリケーションコードだけでなく、`vendor/`で宣言されたサービスも監査します。

```console
composer require --dev igor-php/igor-php
vendor/bin/igor-php .
```

## Symfonyのホットリロード

[Symfony Docker](https://github.com/dunglas/symfony-docker)では、ホットリロードがデフォルトで有効になっています。

Symfony Dockerを使用せずに[ホットリロード](hot-reload.md)機能を使用するには、[Mercure](mercure.md)を有効にし、`Caddyfile`の`php_server`ディレクティブに`hot_reload`サブディレクティブを追加します：

```caddyfile
localhost

mercure {
	anonymous
}

root public/
php_server {
	hot_reload
	worker ./public/index.php
}
```

次に、`templates/base.html.twig`ファイルに以下のコードを追加します：

```twig
{# templates/base.html.twig #}
{% if app.request.server.has('FRANKENPHP_HOT_RELOAD') %}
    <meta name="frankenphp-hot-reload:url" content="{{ app.request.server.get('FRANKENPHP_HOT_RELOAD') }}">
    <script src="https://cdn.jsdelivr.net/npm/idiomorph/dist/idiomorph.min.js"></script>
    <script src="https://cdn.jsdelivr.net/npm/frankenphp-hot-reload/+esm" type="module"></script>
{% endif %}
```

最後に、Symfonyプロジェクトのルートディレクトリから`frankenphp run`を実行します。

## アセットの事前圧縮

Symfonyの[AssetMapperコンポーネント](https://symfony.com/doc/current/frontend/asset_mapper.html)は、デプロイ時にBrotliとZstandardでアセットを事前圧縮できます。FrankenPHPは（Caddyの`file_server`を通じて）これらの事前圧縮済みファイルを直接配信できるため、その場で圧縮するオーバーヘッドを回避できます。

1. アセットをコンパイルして圧縮します：

   ```console
   php bin/console asset-map:compile
   ```

2. 事前圧縮済みアセットを配信するように`Caddyfile`を更新します：

   ```caddyfile
   # Caddyfile
   localhost

   root public/

   handle /assets/* {
   	file_server {
   		precompressed zstd br gzip
   	}
   }

   php_server {
   	worker ./public/index.php
   }
   ```

`precompressed`ディレクティブは、要求されたファイルの事前圧縮版（例：`app.css.zst`、`app.css.br`）を探し、クライアントがサポートしている場合はそれを直接配信するようCaddyに指示します。

## 大きな静的ファイルの配信（`X-Sendfile`）

FrankenPHPは、PHPコードの実行後（アクセス制御や統計など）に[大きな静的ファイルを効率的に配信する](x-sendfile.md)ことをサポートしています。

Symfony HttpFoundationは[この機能をネイティブにサポート](https://symfony.com/doc/current/components/http_foundation.html#serving-files)しています。
[`Caddyfile`を設定](x-sendfile.md#frankenphpのcaddyfileでx-accel-redirectを設定する)すると、`X-Accel-Redirect`ヘッダーの正しい値を自動的に決定してレスポンスに追加します：

```php
use Symfony\Component\HttpFoundation\BinaryFileResponse;

BinaryFileResponse::trustXSendfileTypeHeader();
$response = new BinaryFileResponse(__DIR__.'/../private-files/file.txt');

// ...
```

## Symfonyアプリのスタンドアロンバイナリ化

[FrankenPHPのアプリケーション埋め込み機能](embed.md)を使用して、Symfonyアプリをスタンドアロンバイナリとして
配布することが可能です。

Symfonyアプリを準備してパッケージ化するには、以下の手順に従ってください：

1. アプリを準備します：

   ```console
   # .git/ などを除去するためにプロジェクトをエクスポート
   mkdir $TMPDIR/my-prepared-app
   git archive HEAD | tar -x -C $TMPDIR/my-prepared-app
   cd $TMPDIR/my-prepared-app

   # 適切な環境変数を設定
   echo APP_ENV=prod > .env.local
   echo APP_DEBUG=0 >> .env.local

   # テストやその他不要ファイルを削除して容量削減
   # あるいは、.gitattributes の export-ignore 属性にこれらを追加してもよい
   rm -Rf tests/

   # 依存パッケージをインストール
   composer install --ignore-platform-reqs --no-dev -a

   # .env を最適化
   composer dump-env prod
   ```

2. アプリのリポジトリに`static-build.Dockerfile`という名前のファイルを作成します：

   ```dockerfile
   # static-build.Dockerfile
   FROM --platform=linux/amd64 dunglas/frankenphp:static-builder-gnu
   # バイナリをmusl-libcシステムで実行する場合は、static-builder-musl を使用してください

   # アプリをコピー
   WORKDIR /go/src/app/dist/app
   COPY . .

   # 静的バイナリをビルド
   WORKDIR /go/src/app/
   RUN EMBED=dist/app/ ./build-static.sh
   ```

   > [!CAUTION]
   >
   > 一部の`.dockerignore`ファイル（例：デフォルトの[Symfony Docker `.dockerignore`](https://github.com/dunglas/symfony-docker/blob/main/.dockerignore)）
   > は`vendor/`ディレクトリと`.env`ファイルを無視します。ビルド前に`.dockerignore`ファイルを調整または削除してください。

3. ビルドします：

   ```console
   docker build -t static-symfony-app -f static-build.Dockerfile .
   ```

4. バイナリを抽出します：

   ```console
   docker cp $(docker create --name static-symfony-app-tmp static-symfony-app):/go/src/app/dist/frankenphp-linux-x86_64 my-app ; docker rm static-symfony-app-tmp
   ```

5. サーバーを起動します：

   ```console
   ./my-app php-server
   ```

利用可能なオプションや他のOS用のバイナリをビルドする方法については、[アプリケーション埋め込み](embed.md)のドキュメントをご覧ください。
