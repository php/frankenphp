# FrankenPHP：适用于 PHP 的现代应用服务器

<h1 align="center"><a href="https://frankenphp.dev"><img src="../../frankenphp.png" alt="FrankenPHP" width="600"></a></h1>

FrankenPHP 是建立在 [Caddy](https://caddyserver.com/) Web 服务器之上的现代 PHP 应用程序服务器。

FrankenPHP 凭借其令人惊叹的功能为你的 PHP 应用程序提供了超能力：[_早期提示_](early-hints.md)、[worker 模式](worker.md)、[实时功能](mercure.md)、[热重载](hot-reload.md)、自动 HTTPS、HTTP/2 和 HTTP/3 支持......

FrankenPHP 可与任何 PHP 应用程序一起使用，并且由于提供了与 worker 模式的官方集成，使你的 Laravel 和 Symfony 项目比以往任何时候都更快。

FrankenPHP 也可以用作独立的 Go 库，将 PHP 嵌入到任何使用 `net/http` 的应用程序中。

[**了解更多** _frankenphp.dev_](https://frankenphp.dev/zh/) 以及查看此演示文稿：

<a href="https://dunglas.dev/2022/10/frankenphp-the-modern-php-app-server-written-in-go/"><img src="https://dunglas.dev/wp-content/uploads/2022/10/frankenphp.png" alt="Slides" width="600"></a>

## 开始

### 安装脚本

在 Linux 和 macOS 上，将以下命令复制到终端中，即可自动安装适用于你平台的版本：

```console
curl https://frankenphp.dev/install.sh | sh
```

在 Windows 上，请在 PowerShell 中运行：

```powershell
irm https://frankenphp.dev/install.ps1 | iex
```

### 独立二进制

我们为 Linux、macOS（Apple Silicon）和 Windows 提供 FrankenPHP 二进制文件，
其中包含 [PHP 8.5](https://www.php.net/releases/8.5/)。

Linux 二进制文件是静态链接的，因此无需安装任何依赖项即可在任何 Linux 发行版上使用。macOS 二进制文件同样是自包含的。
它们包含大多数常用的 PHP 扩展。
Windows 压缩包包含适用于 Windows 的官方 PHP 二进制文件。

[下载 FrankenPHP](https://github.com/php/frankenphp/releases)

最新版本的二进制文件每天都会重新构建，以包含 PHP 安全修复。请参阅[如何验证和固定它们](production.md#独立二进制文件的更新)。

### rpm 软件包

我们的维护者为所有使用 `dnf` 的系统提供 rpm 包。安装方式：

```console
sudo dnf install https://rpm.henderkes.com/static-php-1-0.noarch.rpm
sudo dnf module enable php-zts:static-8.5 # 可用 8.2-8.5
sudo dnf install frankenphp
```

**安装扩展：** `sudo dnf install php-zts-<extension>`

对于默认不可用的扩展，请使用 [PIE](https://github.com/php/pie)：

```console
sudo dnf install pie-zts
sudo pie-zts install asgrim/example-pie-extension
```

### deb 软件包

我们的维护者为所有使用 `apt` 的系统提供 deb 包。安装方式：

```console
VERSION=85 # 可用 82-85
sudo curl https://pkg.henderkes.com/api/packages/${VERSION}/debian/repository.key -o /etc/apt/keyrings/static-php${VERSION}.asc
echo "deb [signed-by=/etc/apt/keyrings/static-php${VERSION}.asc] https://pkg.henderkes.com/api/packages/${VERSION}/debian php-zts main" | sudo tee -a /etc/apt/sources.list.d/static-php${VERSION}.list
sudo apt update
sudo apt install frankenphp
```

**安装扩展：** `sudo apt install php-zts-<extension>`

对于默认不可用的扩展，请使用 [PIE](https://github.com/php/pie)：

```console
sudo apt install pie-zts
sudo pie-zts install asgrim/example-pie-extension
```

### apk 软件包

我们的维护者为所有使用 `apk` 的系统提供 apk 包。安装方式：

```console
VERSION=85 # 可用 82-85
echo "https://pkg.henderkes.com/api/packages/${VERSION}/alpine/main/php-zts" | sudo tee -a /etc/apk/repositories
KEYFILE=$(curl -sJOw '%{filename_effective}' https://pkg.henderkes.com/api/packages/${VERSION}/alpine/key)
sudo mv ${KEYFILE} /etc/apk/keys/ &&
sudo apk update &&
sudo apk add frankenphp
```

**安装扩展：** `sudo apk add php-zts-<extension>`

对于默认不可用的扩展，请使用 [PIE](https://github.com/php/pie)：

```console
sudo apk add pie-zts
sudo pie-zts install asgrim/example-pie-extension
```

### Homebrew

FrankenPHP 也作为 [Homebrew](https://brew.sh) 软件包提供，适用于 macOS 和 Linux 系统。

```console
brew install dunglas/frankenphp/frankenphp
```

**安装扩展：** 使用 [PIE](https://github.com/php/pie)。

### 用法

要提供当前目录的内容，请运行：

```console
frankenphp php-server
```

你还可以使用以下命令运行命令行脚本：

```console
frankenphp php-cli /path/to/your/script.php
```

对于 deb 和 rpm 软件包，还可以启动 systemd 服务：

```console
sudo systemctl start frankenphp
```

### Docker

此外，还可以使用 [Docker 镜像](docker.md)：

```console
docker run -v .:/app/public \
    -p 80:80 -p 443:443 -p 443:443/udp \
    dunglas/frankenphp
```

访问 `https://localhost`，尽情享受吧！

> [!TIP]
>
> 不要尝试使用 `https://127.0.0.1`。使用 `https://localhost` 并接受自签名证书。
> 使用 [`SERVER_NAME` 环境变量](config.md#环境变量) 更改要使用的域。

## 文档

- [经典模式](classic.md)
- [Worker 模式](worker.md)
- [从 Nginx/PHP-FPM 迁移](migrate.md)
- [早期提示支持（103 HTTP 状态码）](early-hints.md)
- [实时功能](mercure.md)
- [日志记录](logging.md)
- [热重载](hot-reload.md)
- [高效地服务大型静态文件](x-sendfile.md)
- [配置](config.md)
- [用 Go 编写 PHP 扩展](extensions.md)
- [Docker 镜像](docker.md)
- [在生产环境中部署](production.md)
- [性能优化](performance.md)
- [创建**独立**、可自行执行的 PHP 应用程序](embed.md)
- [创建静态二进制文件](static.md)
- [从源代码编译](compile.md)
- [可观测性](observability.md)
- [WordPress 集成](wordpress.md)
- [Symfony 集成](symfony.md)
- [Laravel 集成](laravel.md)
- [Yii3 集成](yii3.md)
- [已知问题](known-issues.md)
- [演示应用程序 (Symfony) 和性能测试](https://github.com/dunglas/frankenphp-demo)
- [作为 Go 库使用](library.md)
- [Go 库文档](https://pkg.go.dev/github.com/dunglas/frankenphp)
- [贡献和调试](CONTRIBUTING.md)
- [内部机制（架构概述）](internals.md)

## 示例和框架

- [Symfony](symfony.md)
- [API Platform](https://api-platform.com/docs/symfony)
- [Laravel](laravel.md)
- [Yii3](yii3.md)
- [Sulu](https://sulu.io/blog/running-sulu-with-frankenphp)
- [WordPress](https://github.com/StephenMiracle/frankenwp)
- [Drupal](https://github.com/dunglas/frankenphp-drupal)
- [Joomla](https://github.com/alexandreelise/frankenphp-joomla)
- [TYPO3](https://github.com/ochorocho/franken-typo3)
- [Magento2](https://github.com/ekino/frankenphp-magento2)
- [WoltLab Suite](https://github.com/SoftCreatRMedia/frankenphp-woltlab-suite)
