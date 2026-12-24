---
title: 使用 Caddyfile、php.ini 和环境变量配置 FrankenPHP
description: 通过 Caddyfile、JSON 或环境变量配置 FrankenPHP 和 Caddy，包括 PHP 运行时调优、worker 模式、文件监控和模块选项。
---

# 配置

FrankenPHP、Caddy 以及 [Mercure](mercure.md) 和 [Vulcain](https://vulcain.rocks) 模块可以使用 [Caddy 支持的格式](https://caddyserver.com/docs/getting-started#your-first-config) 进行配置。

最常见的格式是 `Caddyfile`，它是一种简单、易读的文本格式。
默认情况下，FrankenPHP 会在当前目录中查找 `Caddyfile`。
你可以使用 `-c` 或 `--config` 选项指定自定义路径。

以下是用于服务 PHP 应用程序的最小 `Caddyfile` 示例：

```caddyfile
# 响应的主机名
localhost

# 可选：提供文件的目录，否则默认为当前目录
#root public/
php_server
```

一个更高级的 `Caddyfile`，支持更多功能并提供方便的环境变量，可以在 [FrankenPHP 仓库中](https://github.com/php/frankenphp/blob/main/caddy/frankenphp/Caddyfile)找到，并随 Docker 镜像提供。

PHP 本身可以[使用 `php.ini` 文件](https://www.php.net/manual/configuration.file.php)进行配置。

根据你的安装方法，FrankenPHP 和 PHP 解释器将在以下位置查找配置文件。

## Docker

FrankenPHP:

- `/etc/frankenphp/Caddyfile`: 主配置文件
- `/etc/frankenphp/Caddyfile.d/*.caddyfile`: 自动加载的附加配置文件

PHP:

- `php.ini`: `/usr/local/etc/php/php.ini`（默认情况下不提供 `php.ini`）
- 附加配置文件: `/usr/local/etc/php/conf.d/*.ini`
- PHP 扩展: `/usr/local/lib/php/extensions/no-debug-zts-<YYYYMMDD>/`
- 你应该复制 PHP 项目提供的官方模板：

```dockerfile
FROM dunglas/frankenphp

# 生产环境:
RUN cp $PHP_INI_DIR/php.ini-production $PHP_INI_DIR/php.ini

# 或开发环境:
RUN cp $PHP_INI_DIR/php.ini-development $PHP_INI_DIR/php.ini
```

## RPM 和 Debian 包

FrankenPHP:

- `/etc/frankenphp/Caddyfile`: 主配置文件
- `/etc/frankenphp/Caddyfile.d/*.caddyfile`: 自动加载的附加配置文件

PHP:

- `php.ini`: `/etc/php-zts/php.ini`（默认情况下提供带有生产预设的 `php.ini` 文件）
- 附加配置文件: `/etc/php-zts/conf.d/*.ini`

## 静态二进制文件

FrankenPHP:

- 在当前工作目录: `Caddyfile`

PHP:

- `php.ini`: 执行 `frankenphp run` 或 `frankenphp php-server` 的目录，然后是 `/etc/frankenphp/php.ini`
- 附加配置文件: `/etc/frankenphp/php.d/*.ini`
- PHP 扩展: 无法加载，将它们打包在二进制文件本身中
- 复制 [PHP 源代码](https://github.com/php/php-src/) 中提供的 `php.ini-production` 或 `php.ini-development` 中的一个。

## Caddyfile 配置

可以在站点块中使用 `php_server` 或 `php` [HTTP 指令](https://caddyserver.com/docs/caddyfile/concepts#directives) 来为你的 PHP 应用程序提供服务。

最小示例：

```caddyfile
localhost {
	# 启用压缩（可选）
	encode zstd br gzip
	# 在当前目录中执行 PHP 文件并提供资源服务
	php_server
}
```

你还可以使用 `frankenphp` [全局选项](https://caddyserver.com/docs/caddyfile/concepts#global-options) 显式配置 FrankenPHP：

```caddyfile
{
	frankenphp {
		num_threads <num_threads> # 设置为处理不由 worker 服务的请求而启动的 PHP 线程数量，worker 线程另外计算。默认：2 倍可用 CPU 数量减去 worker 占用的线程后剩余的数量，至少为一个。
		max_threads <num_threads> # 限制可以同时运行的 PHP 线程数量，包括 worker 线程。默认：启动时启动的线程数。可以设置为 'auto'。
		max_wait_time <duration> # 设置请求在超时之前可以等待的最大时间，直到找到一个空闲的 PHP 线程。默认：禁用。
		max_idle_time <duration> # 设置一个自动扩展的线程在被停用之前可以空闲的最长时间。默认：5s。
		max_requests <num> # (实验性) 设置一个 PHP 线程在重启前将处理的最大请求数，这有助于缓解内存泄漏问题。适用于常规线程和 worker 线程。默认值：0 (无限制)。
		php_ini <key> <value> # 设置一个 php.ini 指令。可以多次使用以设置多个指令。
		worker {
			file <path> # 设置 worker 脚本的路径。
			num <num> # 设置要启动的 PHP 线程数量，默认为可用 CPU 数量的 2 倍。
			env <key> <value> # 设置一个额外的环境变量为给定的值。可以多次指定以设置多个环境变量。
			watch <path> # 设置要监视文件更改的路径。可以为多个路径多次指定。
			name <name> # 设置 worker 的名称，用于日志和指标。默认值：worker 文件的绝对路径。
			max_consecutive_failures <num> # 设置在 worker 被视为不健康之前的最大连续失败次数，-1 意味着 worker 将始终重新启动。默认值：6。
		}
	}
}

# ...
```

或者，你可以使用 `worker` 选项的一行简短形式：

```caddyfile
{
	frankenphp {
		worker <file> <num>
	}
}

# ...
```

如果你在同一服务器上服务多个应用程序，你还可以定义多个 worker：

```caddyfile
app.example.com {
    root /path/to/app/public
	php_server {
		root /path/to/app/public # 允许更好的缓存
		worker index.php <num>
	}
}

other.example.com {
    root /path/to/other/public
	php_server {
		root /path/to/other/public
		worker index.php <num>
	}
}

# ...
```

使用 `php_server` 指令通常是你需要的，
但是如果你需要完全控制，你可以使用更低级的 `php` 指令。
`php` 指令将所有输入传递给 PHP，而不是先检查
它是否为 PHP 文件。在[性能页面](performance.md#try_files)中了解更多关于它的信息。
如果请求路径不包含任何 `split_path` 扩展名，则会返回 404，除非 worker 处理了它。

使用 `php_server` 指令等同于以下配置：

```caddyfile
route {
	# 为目录请求添加尾斜杠
	@canonicalPath {
		file {path}/index.php
		not path */
	}
	redir @canonicalPath ./{http.request.orig_uri.path.file_escaped}/{http.request.orig_uri.prefixed_query} 308
	# 如果请求的文件不存在，则尝试索引文件
	@indexFiles file {
		try_files {path} {path}/index.php index.php
		split_path .php
	}
	rewrite @indexFiles {http.matchers.file.relative}
	# FrankenPHP!
	@phpFiles path *.php
	php @phpFiles
	file_server
}
```

`php_server` 和 `php` 指令有以下选项：

```caddyfile
php_server [<matcher>] {
	root <directory> # 设置站点的根文件夹。默认值：`root` 指令。
	split_path <delim...> # 设置用于将 URI 分割成两部分的子字符串。第一个位于路径段末尾的匹配子字符串将用来将 "路径信息" 与路径分开。第一部分后缀为匹配的子字符串，并将被视为实际资源（CGI 脚本）名称。第二部分将被设置为脚本使用的 PATH_INFO。默认值：`.php`
	resolve_root_symlink false # 禁用通过评估符号链接（如果存在）将 `root` 目录解析为其实际值（默认启用）。
	name <name> # 设置此服务器的名称，用于归属 worker、指标和日志。默认：外层路由的第一个主机匹配器，或第一个监听地址。
	env <key> <value> # 设置一个额外的环境变量为给定的值。可以多次指定以设置多个环境变量。
	file_server off # 禁用内置的 file_server 指令。
	file_server { # 配置内置的 file_server 指令。接受除 root 之外的所有 file_server 选项，例如 `precompressed zstd br gzip`。
		<options...>
	}
	request_body_timeout <duration> # 设置读取请求体的空闲超时：停滞（慢速 POST）的客户端会被 408 响应切断，脚本不会基于不完整的请求体运行，而持续稳定的上传无论大小都会成功。默认：60s。设置为 0 可禁用。
	worker { # 为此服务器创建特定的 worker。可以多次指定以创建多个 worker。
		file <path> # 设置 worker 脚本的路径，可以相对于 php_server 根目录
		num <num> # 设置要启动的 PHP 线程数，默认为可用 CPU 数量的 2 倍
		name <name> # 设置 worker 的名称，用于日志和指标。默认：worker 文件的绝对路径。如果名称已被使用，则会附加数字。
		watch <path> # 设置要监视文件更改的路径。可以为多个路径多次指定。
		env <key> <value> # 设置一个额外的环境变量为给定值。可以多次指定以设置多个环境变量。此 worker 的环境变量也从父级 php_server 继承，但可以在此处覆盖。
		match <path> # 将 worker 匹配到路径模式。覆盖 try_files，并且只能在 php_server 指令中使用。
	}
	worker <other_file> <num> # 也可以像在全局 frankenphp 块中那样使用简短形式。
}
```

### 监视文件更改

由于 worker 只会启动你的应用程序一次并将其保留在内存中，
因此对你的 PHP 文件的任何更改不会立即反映出来。

Worker 可以通过 `watch` 指令在文件更改时重新启动。
这对开发环境很有用。

```caddyfile
{
	frankenphp {
		worker {
			file  /path/to/app/public/worker.php
			watch
		}
	}
}
```

此功能通常与[热重载](hot-reload.md)结合使用。

如果没有指定 `watch` 目录，它将回退到 `./**/*.{env,php,twig,yaml,yml}`，
这将监视 FrankenPHP 进程启动目录及其子目录中的所有 `.env`、`.php`、`.twig`、`.yaml` 和 `.yml` 文件。
你也可以通过 [shell 文件名模式](https://pkg.go.dev/path/filepath#Match) 指定一个或多个目录：

```caddyfile
{
	frankenphp {
		worker {
			file  /path/to/app/public/worker.php
			watch /path/to/app # 监视 /path/to/app 所有子目录中的所有文件
			watch /path/to/app/*.php # 监视位于 /path/to/app 中以 .php 结尾的文件
			watch /path/to/app/**/*.php # 监视 /path/to/app 及子目录中的 PHP 文件
			watch /path/to/app/**/*.{php,twig} # 在 /path/to/app 及其子目录中监视 PHP 和 Twig 文件
		}
	}
}
```

- `**` 模式表示递归监视
- 目录也可以是相对的（相对于FrankenPHP进程启动的位置）
- 如果你定义了多个 worker，当文件发生更改时，将重新启动所有 worker。
- 请谨慎监视在运行时创建的文件（如日志），因为它们可能导致不必要的 worker 重启。

文件监视器基于[e-dant/watcher](https://github.com/e-dant/watcher)。

## 将 worker 匹配到一条路径

在传统的 PHP 应用程序中，脚本总是放在公共目录中。
这对于 worker 脚本也是如此，这些脚本被视为任何其他 PHP 脚本。
如果你想将 worker 脚本放在公共目录外，可以通过 `match` 指令来实现。

`match` 指令是 `try_files` 的一种优化替代方案，仅在 `php_server` 和 `php` 内部可用。
以下示例将始终在公共目录中提供文件（如果存在），否则会将请求转发给与路径模式匹配的 worker。

```caddyfile
php_server {
	worker {
		file /path/to/worker.php # 文件可以在公共路径之外
		match /api/* # 所有以 /api/ 开头的请求将由此 worker 处理
	}
}
```

当 `match` 将请求路由到 worker 时，`PATH_INFO` 和 `DOCUMENT_URI` 始终为空。当 worker 脚本位于文档根目录内时，`SCRIPT_NAME` 和 `PHP_SELF` 为该脚本的名称，否则为空。

## 在处理一定数量请求后重启线程 (实验性)

FrankenPHP 可以在 PHP 线程处理完给定数量的请求后自动重启它们。
当一个线程达到限制时，它会被完全重启，清除所有内存和状态。
在重启期间，其他线程会继续处理请求。

如果你注意到内存随着时间增长，理想的解决方案是将泄漏报告给负责的扩展或库维护者。
但是，当修复依赖于你无法控制的第三方时，`max_requests` 提供了一个务实且有望临时的生产环境解决方案：

```caddyfile
{
	frankenphp {
		max_requests 500
	}
}
```

## 环境变量

可以使用以下环境变量在不修改 `Caddyfile` 的情况下注入 Caddy 指令：

- `SERVER_NAME`: 更改[监听的地址](https://caddyserver.com/docs/caddyfile/concepts#addresses)，提供的主机名也将用于生成的 TLS 证书。
- `SERVER_ROOT`: 更改网站的根目录，默认为 `public/`。
- `CADDY_GLOBAL_OPTIONS`: 注入[全局选项](https://caddyserver.com/docs/caddyfile/options)
- `FRANKENPHP_CONFIG`: 在 `frankenphp` 指令下注入配置

与 FPM 和 CLI SAPI 一样，环境变量默认在 `$_SERVER` 超全局中暴露。

[`variables_order` PHP 指令](https://www.php.net/manual/ini.core.php#ini.variables-order)中 `S` 的值始终等于 `ES`，无论 `E` 在该指令中的其他位置如何。

## PHP 配置

为了加载[附加的 PHP 配置文件](https://www.php.net/manual/configuration.file.php#configuration.file.scan)，可以使用 `PHP_INI_SCAN_DIR` 环境变量。设置后，PHP 将加载给定目录中所有带有 `.ini` 扩展名的文件。

你还可以通过在 `Caddyfile` 中使用 `php_ini` 指令来更改 PHP 配置：

```caddyfile
{
    frankenphp {
        php_ini memory_limit 256M

        # 或者

        php_ini {
            memory_limit 256M
            max_execution_time 15
        }
    }
}
```

### 禁用 HTTPS

默认情况下，FrankenPHP 会自动为所有主机名（包括 `localhost`）启用 HTTPS。
如果你想禁用 HTTPS（例如在开发环境中），你可以将 `SERVER_NAME` 环境变量设置为 `http://` 或 `:80`。

或者，你可以使用 [Caddy 文档](https://caddyserver.com/docs/automatic-https#activation) 中描述的所有其他方法。

如果你想将 HTTPS 与 `127.0.0.1` IP 地址而不是 `localhost` 主机名一起使用，请阅读[已知问题](known-issues.md#在-docker-中使用-https127001)部分。

### 全双工 (HTTP/1)

在使用 HTTP/1.x 时，可能希望启用全双工模式，以便在整个请求体被读取之前允许写入响应。(例如：[Mercure](mercure.md)、WebSocket、Server-Sent Events 等)。

这是一个可选配置，需要添加到 `Caddyfile` 中的全局选项中：

```caddyfile
{
  servers {
    enable_full_duplex
  }
}
```

> [!CAUTION]
>
> 启用此选项可能导致不支持全双工的旧 HTTP/1.x 客户端死锁。

这也可以通过 `CADDY_GLOBAL_OPTIONS` 环境变量配置来实现：

```sh
CADDY_GLOBAL_OPTIONS="servers {
  enable_full_duplex
}"
```

你可以在[Caddy文档](https://caddyserver.com/docs/caddyfile/options#enable-full-duplex)中找到有关此设置的更多信息。

### 请求体大小限制

为了限制请求体的大小，请使用 [`request_body`](https://caddyserver.com/docs/caddyfile/directives/request_body) 指令：

```caddyfile
request_body {
	max_size 10MB
}
```

请求体超过限制的请求将收到 `413 Request Entity Too Large` 响应。
如果 PHP 在脚本启动前读取请求体（如带有 `Content-Type` 的 `POST` 请求，例如表单和文件上传），则脚本不会运行。
如果脚本通过 `php://input` 或 `request_parse_body()` 自己读取请求体，一旦达到限制，读取将抛出 `FrankenPHP\RequestBodyTooLargeException` 异常，因此截断的请求体永远不会被误认为是完整的。

### 不完整的请求体

如果无法完整读取请求体（客户端在请求体结束前关闭连接、请求体在达到其声明的 `Content-Length` 之前结束、分块请求体没有终止、HTTP/2 或 HTTP/3 流被重置，或 `request_body_timeout` 到期），FrankenPHP 会以 `400 Bad Request` 响应拒绝请求，超时则返回 `408 Request Timeout`。
如果 PHP 在脚本启动前读取请求体，则脚本不会运行。
如果脚本通过 `php://input` 或 `request_parse_body()` 自己读取请求体，读取将抛出 `FrankenPHP\RequestBodyIncompleteException` 异常，因此截断的请求体永远不会被误认为是完整的。如果尚未发送任何响应头，400 或 408 响应会取代脚本的输出。
`FrankenPHP\RequestBodyIncompleteException` 和 `FrankenPHP\RequestBodyTooLargeException` 都继承自 `FrankenPHP\RequestBodyException`，因此一个 `catch` 即可同时处理两者。发生其中任一异常后，读取 `php://input` 会得到空字符串。

## 启用调试模式

使用 Docker 镜像时，将 `CADDY_GLOBAL_OPTIONS` 环境变量设置为 `debug` 以启用调试模式：

```console
docker run -v $PWD:/app/public \
    -e CADDY_GLOBAL_OPTIONS=debug \
    -p 80:80 -p 443:443 -p 443:443/udp \
    dunglas/frankenphp
```

## Shell 补全

FrankenPHP 提供对 Bash、Zsh、Fish 和 PowerShell 的内置 shell 补全支持。这为所有命令（包括 `php-server`、`php-cli` 和 `extension-init` 等自定义命令）及其标志启用了自动补全。

### Bash

要在当前 shell 会话中加载补全：

```console
source <(frankenphp completion bash)
```

要为每个新会话加载补全，运行：

**Linux:**

```console
frankenphp completion bash > /usr/share/bash-completion/completions/frankenphp
```

**macOS:**

```console
frankenphp completion bash > $(brew --prefix)/share/bash-completion/completions/frankenphp
```

### Zsh

如果你的环境中尚未启用 shell 补全，你将需要启用它。你可以执行以下命令一次：

```console
echo "autoload -U compinit; compinit" >> ~/.zshrc
```

要为每个会话加载补全，请执行一次：

```console
frankenphp completion zsh > "${fpath[1]}/_frankenphp"
```

你需要启动一个新的 shell 会话才能使此设置生效。

### Fish

要在当前 shell 会话中加载补全：

```console
frankenphp completion fish | source
```

要为每个新会话加载补全，请执行一次：

```console
frankenphp completion fish > ~/.config/fish/completions/frankenphp.fish
```

### PowerShell

要在当前 shell 会话中加载补全：

```powershell
frankenphp completion powershell | Out-String | Invoke-Expression
```

要为每个新会话加载补全，请执行一次：

```powershell
frankenphp completion powershell | Out-File -FilePath (Join-Path (Split-Path $PROFILE) "frankenphp.ps1")
Add-Content -Path $PROFILE -Value '. (Join-Path (Split-Path $PROFILE) "frankenphp.ps1")'
```

你需要启动一个新的 shell 会话才能使此设置生效。
