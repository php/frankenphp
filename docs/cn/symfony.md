---
title: 使用 FrankenPHP 运行 Symfony（Docker、worker 模式、热重载）
description: 如何使用 Symfony Docker、本地安装、worker 模式、热重载、AssetMapper 和 X-Sendfile 通过 FrankenPHP 运行 Symfony 应用程序。
---

# Symfony

## 使用 Symfony Docker 运行 Symfony

对于 [Symfony](https://symfony.com) 项目，我们建议使用 [Symfony Docker](https://github.com/dunglas/symfony-docker)，这是由 FrankenPHP 作者维护的官方 Symfony Docker 设置。它提供了一个完整的基于 Docker 的环境，开箱即用地支持 FrankenPHP、自动 HTTPS、HTTP/2、HTTP/3 和 worker 模式。

## 在本地使用 FrankenPHP 安装 Symfony

或者，你可以从本地机器上使用 FrankenPHP 运行 Symfony 项目：

1. [安装 FrankenPHP](README.md#开始)
2. 将以下配置添加到 Symfony 项目根目录中名为 `Caddyfile` 的文件中：

   ```caddyfile
   # Caddyfile
   # 服务器的域名
   localhost

   root public/
   php_server {
   	# 跳过目录索引查找，Symfony 通过 index.php 路由所有请求
   	try_files {path} index.php
   	# 可选：启用 worker 模式以获得更好的性能
   	worker ./public/index.php
   }
   ```

   有关进一步的优化，请参阅[性能文档](performance.md)。

3. 从 Symfony 项目的根目录启动 FrankenPHP：`frankenphp run`

## 使用 FrankenPHP 的 Symfony worker 模式

自 Symfony 7.4 起，原生支持 FrankenPHP worker 模式。

对于旧版本，请安装 [PHP Runtime](https://github.com/php-runtime/runtime) 的 FrankenPHP 包：

```console
composer require runtime/frankenphp-symfony
```

通过定义 `APP_RUNTIME` 环境变量来使用 FrankenPHP Symfony Runtime，从而启动你的应用服务器：

```console
docker run \
    -e FRANKENPHP_CONFIG="worker ./public/index.php" \
    -e APP_RUNTIME=Runtime\\FrankenPhpSymfony\\Runtime \
    -v $PWD:/app \
    -p 80:80 -p 443:443 -p 443:443/udp \
    dunglas/frankenphp
```

了解有关 [worker 模式](worker.md)的更多信息。

### 审查 worker 兼容性

[Igor PHP](https://github.com/igor-php/igor-php) 是一个静态 linter，可在状态泄漏影响生产环境之前扫描 Symfony 项目中的此类问题：缺少 `ResetInterface` 的服务、未重置的有状态属性、可变的局部静态变量、`exit()`/`die()` 调用以及对超全局变量的写入。它会审查你的应用程序代码以及在 `vendor/` 中声明的服务。

```console
composer require --dev igor-php/igor-php
vendor/bin/igor-php .
```

## Symfony 的热重载

[Symfony Docker](https://github.com/dunglas/symfony-docker) 默认启用热重载。

要在不使用 Symfony Docker 的情况下使用[热重载](hot-reload.md)功能，请启用 [Mercure](mercure.md)，并在 `Caddyfile` 中将 `hot_reload` 子指令添加到 `php_server` 指令：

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

然后，将以下代码添加到你的 `templates/base.html.twig` 文件中：

```twig
{# templates/base.html.twig #}
{% if app.request.server.has('FRANKENPHP_HOT_RELOAD') %}
    <meta name="frankenphp-hot-reload:url" content="{{ app.request.server.get('FRANKENPHP_HOT_RELOAD') }}">
    <script src="https://cdn.jsdelivr.net/npm/idiomorph/dist/idiomorph.min.js"></script>
    <script src="https://cdn.jsdelivr.net/npm/frankenphp-hot-reload/+esm" type="module"></script>
{% endif %}
```

最后，从 Symfony 项目的根目录运行 `frankenphp run`。

## 预压缩资源

Symfony 的 [AssetMapper 组件](https://symfony.com/doc/current/frontend/asset_mapper.html)可以在部署期间使用 Brotli 和 Zstandard 预压缩资源。FrankenPHP（通过 Caddy 的 `file_server`）可以直接提供这些预压缩文件，从而避免即时压缩的开销。

1. 编译并压缩你的资源：

   ```console
   php bin/console asset-map:compile
   ```

2. 更新你的 `Caddyfile` 以提供预压缩的资源：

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

`precompressed` 指令告诉 Caddy 查找所请求文件的预压缩版本（例如 `app.css.zst`、`app.css.br`），并在客户端支持时直接提供它们。

## 提供大型静态文件（`X-Sendfile`）

FrankenPHP 支持在执行 PHP 代码（用于访问控制、统计等）之后[高效地提供大型静态文件](x-sendfile.md)。

Symfony HttpFoundation [原生支持此功能](https://symfony.com/doc/current/components/http_foundation.html#serving-files)。
在[配置你的 `Caddyfile`](x-sendfile.md#在-frankenphp-caddyfile-中配置-x-accel-redirect) 之后，它会自动确定 `X-Accel-Redirect` 头的正确值并将其添加到响应中：

```php
use Symfony\Component\HttpFoundation\BinaryFileResponse;

BinaryFileResponse::trustXSendfileTypeHeader();
$response = new BinaryFileResponse(__DIR__.'/../private-files/file.txt');

// ...
```

## Symfony 应用程序作为独立的可执行文件

使用 [FrankenPHP 的应用嵌入功能](embed.md)，可以将 Symfony 应用程序作为
独立的二进制文件分发。

按照以下步骤准备和打包你的 Symfony 应用程序：

1. 准备你的应用：

   ```console
   # 导出项目以去除 .git/ 等内容
   mkdir $TMPDIR/my-prepared-app
   git archive HEAD | tar -x -C $TMPDIR/my-prepared-app
   cd $TMPDIR/my-prepared-app

   # 设置适当的环境变量
   echo APP_ENV=prod > .env.local
   echo APP_DEBUG=0 >> .env.local

   # 删除测试和其他不必要的文件以节省空间
   # 或者，在 .gitattributes 文件中为这些文件添加 export-ignore 属性
   rm -Rf tests/

   # 安装依赖项
   composer install --ignore-platform-reqs --no-dev -a

   # 优化 .env
   composer dump-env prod
   ```

2. 在你的应用程序的存储库中创建一个名为 `static-build.Dockerfile` 的文件：

   ```dockerfile
   # static-build.Dockerfile
   FROM --platform=linux/amd64 dunglas/frankenphp:static-builder-gnu
   # 如果你打算在 musl-libc 系统上运行该二进制文件，请使用 static-builder-musl

   # 复制你的应用
   WORKDIR /go/src/app/dist/app
   COPY . .

   # 构建静态二进制文件
   WORKDIR /go/src/app/
   RUN EMBED=dist/app/ ./build-static.sh
   ```

   > [!CAUTION]
   >
   > 一些 `.dockerignore` 文件（例如默认的 [Symfony Docker `.dockerignore`](https://github.com/dunglas/symfony-docker/blob/main/.dockerignore)）
   > 将忽略 `vendor/` 目录和 `.env` 文件。在构建之前，请确保调整或删除 `.dockerignore` 文件。

3. 构建：

   ```console
   docker build -t static-symfony-app -f static-build.Dockerfile .
   ```

4. 提取二进制文件：

   ```console
   docker cp $(docker create --name static-symfony-app-tmp static-symfony-app):/go/src/app/dist/frankenphp-linux-x86_64 my-app ; docker rm static-symfony-app-tmp
   ```

5. 启动服务器：

   ```console
   ./my-app php-server
   ```

了解有关可用选项的更多信息，以及如何为其他操作系统构建二进制文件，请参见[应用程序嵌入](embed.md)
文档。
