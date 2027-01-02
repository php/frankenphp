---
title: 使用 libphp.so 从源码编译 FrankenPHP
description: 在 Linux、macOS、FreeBSD 和 Windows 上从源码构建 FrankenPHP，通过 xcaddy 或 go build 将 PHP 链接为共享库，并添加自定义 Caddy 模块和扩展。
---

# 从源码编译

本文档解释了如何创建一个将 PHP 加载为共享库的 FrankenPHP 二进制文件。
这是推荐的方法。

或者，也可以创建 [完全和大部分静态构建](static.md)。

> [!NOTE]
>
> 要在 Windows 上编译 FrankenPHP，请遵循[贡献文档中的 Windows 开发部分](https://frankenphp.dev/docs/contributing/#windows-development)。

## 安装 PHP

FrankenPHP 兼容 PHP 8.2 及更高版本。

只有[由 PHP 项目支持的 PHP 版本](https://www.php.net/supported-versions.php)以及它们的最新补丁版本受支持：PHP 在新的补丁版本中发布错误修复和安全修复。

### 使用 Homebrew（Linux 和 Mac）

安装与 FrankenPHP 兼容的 libphp 版本的最简单方法是使用由 [Homebrew PHP](https://github.com/shivammathur/homebrew-php) 提供的 ZTS 软件包。

首先，如果尚未安装，请安装 [Homebrew](https://brew.sh)。

然后，安装 PHP 的 ZTS 变体、Brotli（可选，用于压缩支持）和 watcher（可选，用于文件更改检测）：

```console
brew install shivammathur/php/php-zts brotli watcher
brew link --overwrite --force shivammathur/php/php-zts
```

### 通过编译 PHP

或者，你可以按照以下步骤，使用 FrankenPHP 所需的选项从源码编译 PHP。

首先，[获取 PHP 源码](https://www.php.net/downloads.php) 并解压：

```console
tar xf php-*
cd php-*/
```

然后，运行带有适合你平台的选项的 `configure` 脚本。
以下 `./configure` 标志是必需的，但你可以添加其他标志，例如用于编译扩展或附加功能。

#### Linux 和 FreeBSD

```console
./configure \
    --enable-embed \
    --enable-zts \
    --disable-zend-signals \
    --enable-zend-max-execution-timers
```

#### Mac

使用 [Homebrew](https://brew.sh/) 包管理器安装所需和可选的依赖项：

```console
brew install libiconv bison brotli re2c pkg-config watcher
echo 'export PATH="/opt/homebrew/opt/bison/bin:$PATH"' >> ~/.zshrc
```

然后运行 configure 脚本：

```console
./configure \
    --enable-embed \
    --enable-zts \
    --disable-zend-signals \
    --with-iconv=/opt/homebrew/opt/libiconv/
```

#### 编译 PHP

最后，编译并安装 PHP：

```console
make -j"$(getconf _NPROCESSORS_ONLN)"
sudo make install
```

## 安装可选依赖项

某些 FrankenPHP 功能依赖于必须安装的可选系统依赖项。
或者，可以通过向 Go 编译器传递构建标签来禁用这些功能。

| 功能                        | 依赖项                                                                                                     | 用于禁用的构建标签 |
| --------------------------- | ---------------------------------------------------------------------------------------------------------- | ------------------ |
| Brotli 压缩                 | [Brotli](https://github.com/google/brotli)                                                                 | nobrotli           |
| 在文件更改时重启 worker     | [Watcher C](https://github.com/e-dant/watcher/tree/release/watcher-c)                                      | nowatcher          |
| [Mercure](mercure.md)       | [Mercure Go 库](https://pkg.go.dev/github.com/dunglas/mercure)（自动安装，基于 AGPL 许可证）                | nomercure          |

## 编译 Go 应用

你现在可以构建最终的二进制文件。

### 使用 xcaddy

推荐的方法是使用 [xcaddy](https://github.com/caddyserver/xcaddy) 来编译 FrankenPHP。
`xcaddy` 还使得添加[自定义 Caddy 模块](https://caddyserver.com/docs/modules/)和 FrankenPHP 扩展变得非常容易：

```console
CGO_ENABLED=1 \
XCADDY_GO_BUILD_FLAGS="-ldflags='-w -s' -tags=nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim" \
CGO_CFLAGS=$(php-config --includes) \
CGO_LDFLAGS="$(php-config --ldflags) $(php-config --libs)" \
xcaddy build \
    --output frankenphp \
    --with github.com/dunglas/frankenphp/caddy \
    --with github.com/dunglas/mercure/caddy \
    --with github.com/dunglas/vulcain/caddy \
    --with github.com/dunglas/caddy-cbrotli
    # 在此处添加额外的 Caddy 模块和 FrankenPHP 扩展
    # 可选地，如果你想从你的 frankenphp 源码进行编译：
    # --with github.com/dunglas/frankenphp=$(pwd) \
    # --with github.com/dunglas/frankenphp/caddy=$(pwd)/caddy

```

要构建时去掉 Brotli，请将 `nobrotli` 添加到 `XCADDY_GO_BUILD_FLAGS` 中，并从上面的命令中移除 `--with github.com/dunglas/caddy-cbrotli`。
该构建标签禁用了 FrankenPHP 的 Brotli 支持，但不会移除显式包含的 Caddy 模块。
保留 `caddy-cbrotli` 模块仍然需要 Brotli 库，即使使用了 `nobrotli`。

> [!TIP]
>
> 如果你使用的是 musl libc（Alpine Linux 上的默认设置）和 Symfony，
> 你可能需要增加默认的栈大小。
> 否则，你可能会遇到诸如 `PHP Fatal error: Maximum call stack size of 83360 bytes reached during compilation. Try splitting expression` 的错误。
>
> 为此，请将 `XCADDY_GO_BUILD_FLAGS` 环境变量更改为类似以下内容：
> `XCADDY_GO_BUILD_FLAGS=$'-ldflags "-w -s -extldflags \'-Wl,-z,stack-size=0x80000\'"'`
> （根据你的应用需求更改栈大小的值）。

### 不使用 xcaddy

或者，可以直接使用 `go` 命令在不使用 `xcaddy` 的情况下编译 FrankenPHP：

```console
curl -L https://github.com/php/frankenphp/archive/refs/heads/main.tar.gz | tar xz
cd frankenphp-main/caddy/frankenphp
CGO_CFLAGS=$(php-config --includes) CGO_LDFLAGS="$(php-config --ldflags) $(php-config --libs)" go build -tags=nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim
```

要构建时去掉 Brotli，请将 `nobrotli` 添加到上面的 `-tags` 列表中。
这也排除了由捆绑命令导入的 Brotli Caddy 模块，因此不需要 Brotli 库。
