---
title: FrankenPHP 性能调优指南
description: 调优 FrankenPHP 以获得更高吞吐量和更低延迟：线程数、worker 模式、glibc 与 musl、Go 运行时、OPcache、JIT 以及 Caddyfile 选项。
---

# 性能

默认情况下，FrankenPHP 尝试在性能和易用性之间提供良好的折衷。
但是，通过使用适当的配置，可以大幅提高性能。

## 调优 FrankenPHP 线程和 worker

默认情况下，FrankenPHP 启动的线程和 worker（在 worker 模式下）数量是可用 CPU 核心数的 2 倍。

适当的值很大程度上取决于你的应用程序是如何编写的、它做什么以及你的硬件。
我们强烈建议更改这些值。为了获得最佳的系统稳定性，建议 `max_threads` x `memory_limit` < `available_memory`，因为 `max_threads` 限制了进程运行的每一个线程。

要找到正确的值，最好运行模拟真实流量的负载测试。
[k6](https://k6.io) 和 [Gatling](https://gatling.io) 是很好的工具。

要配置线程数，请使用全局 `frankenphp` 指令的 `num_threads` 选项。

要更改 worker 数量，请使用 `frankenphp` 指令的 `worker` 部分的 `num` 选项。

`num_threads` 计算的是由非 worker 服务的请求所使用的线程数，而 worker 启动的线程是在此基础之上叠加的，因此给 worker 赋予更多的线程绝不会夺走站点其余部分的容量。`max_threads` 限制了整个进程（包括 worker），这也是 `auto` 的内存启发式算法所限制的范围。启动日志会将其总和报告为 `total_threads` 和 `worker_threads`。

### `max_threads`

虽然准确了解你的流量情况总是更好，但现实应用往往更加
不可预测。`max_threads` [配置](config.md#caddyfile-配置) 允许 FrankenPHP 在运行时自动生成额外线程，直到指定的限制。
`max_threads` 可以帮助你确定需要多少线程来处理你的流量，并可以使服务器对延迟峰值更具弹性。
如果设置为 `auto`，限制将通过将可用内存除以 `php.ini` 中的 `memory_limit` 来估算。
可用内存是系统的内存，受 Go 运行时内存限制的上限约束：`frankenphp run` 和 `frankenphp php-server`
将其设置为容器内存限制的 90%，或者在没有容器限制时设置为系统内存的 90%（`AUTOMEMLIMIT` 会改变此比例），
而 `GOMEMLIMIT` 会显式设置它。如果无法做到这一点，例如在没有 `GOMEMLIMIT` 的 Linux 之外的环境中，
`auto` 将改为默认使用启动时启动线程数的两倍。请记住，`auto` 可能会严重低估所需的线程数。
`max_threads` 类似于 PHP-FPM 的 [pm.max_children](https://www.php.net/manual/install.fpm.configuration.php#pm.max-children)。主要区别是 FrankenPHP 使用线程而不是
进程，并根据需要自动在不同的 worker 脚本和“经典模式”之间委派它们。

## 用于更高吞吐量的 Worker 模式

启用 [FrankenPHP worker 模式](worker.md) 可以显著提高性能，
但你的应用必须适配以兼容此模式：
你需要创建一个 worker 脚本并确保应用没有内存泄漏。

## 避免在生产环境中使用 musl：优先选择 glibc 构建

官方 Docker 镜像的 Alpine Linux 变体和我们提供的默认二进制文件使用的是 [musl libc](https://musl.libc.org)。

众所周知，当使用这个替代 C 库而不是传统的 GNU 库时，PHP [更慢](https://gitlab.alpinelinux.org/alpine/aports/-/issues/14381)，
特别是在以 ZTS 模式（线程安全）编译时，这是 FrankenPHP 所必需的。在大量线程的环境中，差异可能非常显著。

另外，[一些 bug 只在使用 musl 时发生](https://github.com/php/php-src/issues?q=sort%3Aupdated-desc+is%3Aissue+is%3Aopen+label%3ABug+musl)。

在生产环境中，我们建议使用链接到 glibc 的 FrankenPHP，并使用适当的优化级别进行编译。

这可以通过使用 Debian Docker 镜像、使用[我们的维护者提供的 .deb、.rpm 或 .apk 包](https://pkgs.henderkes.com)，或通过[从源代码编译 FrankenPHP](compile.md) 来实现。

对于更精简或更安全的容器，你可能需要考虑[加固的 Debian 镜像](docker.md#强化镜像)而不是 Alpine。

## FrankenPHP 的 Go 运行时配置

FrankenPHP 是用 Go 编写的。

一般来说，Go 运行时不需要任何特殊配置，但在某些情况下，
特定的配置可以提高性能。

你可能想要将 `GODEBUG` 环境变量设置为 `cgocheck=0`（FrankenPHP Docker 镜像中的默认值）。

如果你在容器（Docker、Kubernetes、LXC...）中运行 FrankenPHP 并限制容器的可用内存，
请将 `GOMEMLIMIT` 环境变量设置为可用内存量。

有关更多详细信息，请[阅读 Go 运行时环境变量参考](https://pkg.go.dev/runtime#hdr-Environment_Variables)，以充分利用运行时。

## `file_server`

默认情况下，`php_server` 指令自动设置文件服务器来
提供存储在根目录中的静态文件（资产）。

此功能很方便，但有成本。
要禁用它，请使用以下配置：

```caddyfile
php_server {
    file_server off
}
```

## `try_files`

除了静态文件和 PHP 文件外，`php_server` 还会尝试提供你应用程序的索引
和目录索引文件（`/path/` -> `/path/index.php`）。如果你不需要目录索引，
你可以通过明确定义 `try_files` 来禁用它们，如下所示：

```caddyfile
php_server {
    try_files {path} index.php
    root /root/to/your/app # 在这里明确添加根目录允许更好的缓存
}
```

这可以显著减少不必要的文件操作数量（对于 worker 模式下的 Symfony 应用，每个请求的 CPU 时间减少约 6%）。
上述配置的 worker 等效项为：

```caddyfile
route {
    php_server { # 如果完全不需要文件服务器，请使用 "php" 而不是 "php_server"
        root /root/to/your/app
        worker /path/to/worker.php {
            match * # 将所有请求直接发送到 worker
        }
    }
}
```

另一种具有 0 个不必要文件系统操作的方法是改用 `php` 指令并按路径将
文件与 PHP 分开。如果你的整个应用程序由一个入口文件提供服务，这种方法效果很好。
一个在 `/assets` 文件夹后面提供静态文件的示例[配置](config.md#caddyfile-配置)可能如下所示：

```caddyfile
# Caddyfile：拆分静态资源和 PHP 请求以跳过文件系统查找
route {
    @assets {
        path /assets/*
    }

    # /assets 后面的所有内容都由文件服务器处理
    file_server @assets {
        root /root/to/your/app
    }

    # 不在 /assets 中的所有内容都由你的索引或 worker PHP 文件处理
    rewrite index.php
    php {
        root /root/to/your/app # 在这里明确添加根目录允许更好的缓存
    }
}
```

## 避免在热路径中使用 Caddyfile 占位符

你可以在 `root` 和 `env` 指令中使用[占位符](https://caddyserver.com/docs/conventions#placeholders)。
但是，这会阻止缓存这些值，并带来显著的性能成本。

如果可能，请避免在这些指令中使用占位符。

## `resolve_root_symlink`

默认情况下，如果文档根目录是符号链接，FrankenPHP 会自动解析它（这对于 PHP 正常工作是必要的）。
如果文档根目录不是符号链接，你可以禁用此功能。

```caddyfile
php_server {
    resolve_root_symlink false
}
```

如果 `root` 指令包含[占位符](https://caddyserver.com/docs/conventions#placeholders)，这将提高性能。
在其他情况下，收益将可以忽略不计。

## FrankenPHP 日志性能

日志显然非常有用，但根据定义，
它需要 I/O 操作和内存分配，这会大大降低性能。
确保你[正确设置日志级别](https://caddyserver.com/docs/caddyfile/options#log)，
并且只记录必要的内容。

## FrankenPHP 的 PHP 性能调优

FrankenPHP 使用官方 PHP 解释器。
所有常见的 PHP 相关性能优化都适用于 FrankenPHP。

特别是：

- 检查 [OPcache](https://www.php.net/manual/book.opcache.php) 是否已安装、启用并正确配置
- 启用 [Composer 自动加载器优化](https://getcomposer.org/doc/articles/autoloader-optimization.md)
- 确保 `realpath` 缓存对于你的应用程序需求足够大
- 使用[预加载](https://www.php.net/manual/opcache.preloading.php)

有关更多详细信息，请阅读[Symfony 性能调优文档](https://symfony.com/doc/current/performance.html)
（即使你不使用 Symfony，大多数提示也很有用）。

### OPcache

OPcache 的默认限制是针对小型应用程序设定的。
对于生产环境中基于框架的应用程序，请提高这些限制：

```caddyfile
{
	frankenphp {
		php_ini {
			opcache.memory_consumption 256
			opcache.interned_strings_buffer 64
			opcache.max_accelerated_files 32531
			opcache.validate_timestamps 0
		}
	}
}
```

将 `opcache.validate_timestamps` 设置为 `0` 后，PHP 不再检查脚本是否已更改：
每次部署后请重启 FrankenPHP 进程，因为重新加载配置或重启 worker 都会保留已缓存的脚本。

### JIT

PHP 自带的 [JIT 编译器](https://www.php.net/manual/opcache.configuration.php#ini.opcache.jit)默认处于禁用状态。
启用 tracing JIT 可以加快大多数应用程序的速度，尤其是在 worker 模式下：

```caddyfile
{
	frankenphp {
		php_ini {
			opcache.jit tracing
		}
	}
}
```

在 Linux 上使用 PHP 8.6 测得的每个请求的 CPU 时间变化：

| 应用程序 | 经典模式 | Worker 模式         |
| -------- | -------- | ------------------- |
| Symfony  | -5%      | -10% 至 -15%        |
| Laravel  | -6%      | -7% 至 -13%（Octane） |

默认情况下，JIT 将编译后的代码存储在 64 MB 的缓冲区中（`opcache.jit_buffer_size`）。
如果 `opcache_get_status()['jit']['buffer_free']` 降至 `0`，JIT 将停止编译新代码：请增大缓冲区。

如果你遇到由 JIT 引起的崩溃，请使用 `opcache.jit disable` 将其禁用并[报告该 bug](https://github.com/php/php-src/issues)。

## 使用规范的 HTTP 头名称

FrankenPHP 以 Go 的规范形式存储响应头：
首字母和每个连字符后的字母大写，其余字母小写（`Content-Type`、`X-Request-Id`）。
当通过 `header()` 或框架（例如 Symfony 的 `$response->headers->set()`）设置的头名称为小写时，
Go 会为每个响应分配一份规范形式的副本。

```php
header('x-request-id: '.$id); // 每个响应都会复制为 "X-Request-Id"
header('X-Request-Id: '.$id); // 按原样使用
```

每个小写名称在每个响应中大约耗费 15 纳秒和一次小的内存分配。
收益虽小但没有代价：头名称不区分大小写，而且 Apache 和搭配 PHP-FPM 的 NGINX 对两种写法的处理方式相同。

对于包含首字母缩写的名称，例如 `ETag` 和 `WWW-Authenticate`，请保留其惯用写法。

## 为慢速端点拆分 FrankenPHP 线程池

应用程序与慢速外部服务交互是很常见的，例如在高负载下往往不可靠或持续需要 10 秒以上才能响应的 API。
在这种情况下，将线程池拆分以拥有专用的“慢速”池可能会很有益。这可以防止慢速端点消耗所有服务器资源/线程，并限制指向慢速端点的请求并发性，类似于连接池。

```caddyfile
# Caddyfile：用于慢速端点的专用 FrankenPHP 线程池
example.com {
    php_server {
        root /app/public # 你的应用程序根目录
        worker index.php {
            match /slow-endpoint/* # 所有路径为 /slow-endpoint/* 的请求都由这个线程池处理
            num 1 # 匹配 /slow-endpoint/* 的请求至少有 1 个线程
            max_threads 20 # 如果需要，允许最多 20 个线程处理匹配 /slow-endpoint/* 的请求
        }
        worker index.php {
            match * # 所有其他请求单独处理
            num 1 # 其他请求至少有 1 个线程，即使慢速端点开始挂起
            max_threads 20 # 如果需要，允许最多 20 个线程处理其他请求
        }
    }
}
```

通常，也建议通过使用消息队列等相关机制，异步处理非常慢的端点。
