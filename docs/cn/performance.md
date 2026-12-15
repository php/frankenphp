---
title: FrankenPHP 性能调优指南
description: 调优 FrankenPHP 以获得更高吞吐量和更低延迟：线程数、worker 模式、glibc 与 musl、Go 运行时、OPcache 以及 Caddyfile 选项。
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
不可预测。`max_threads` [配置](config.md#caddyfile-config) 允许 FrankenPHP 在运行时自动生成额外线程，直到指定的限制。
`max_threads` 可以帮助你确定需要多少线程来处理你的流量，并可以使服务器对延迟峰值更具弹性。
如果设置为 `auto`，限制将通过将可用内存除以 `php.ini` 中的 `memory_limit` 来估算。
可用内存是系统的内存，受 Go 运行时内存限制的上限约束：`frankenphp run` 和 `frankenphp php-server`
将其设置为容器内存限制的 90%，或者在没有容器限制时设置为系统内存的 90%（`AUTOMEMLIMIT` 会改变此比例），
而 `GOMEMLIMIT` 会显式设置它。如果无法做到这一点，例如在没有 `GOMEMLIMIT` 的 Linux 之外的环境中，
`auto` 将改为默认使用启动时启动线程数的两倍。请记住，`auto` 可能会严重低估所需的线程数。
`max_threads` 类似于 PHP-FPM 的 [pm.max_children](https://www.php.net/manual/install.fpm.configuration.php#pm.max-children)。主要区别是 FrankenPHP 使用线程而不是
进程，并根据需要自动在不同的 worker 脚本和“经典模式”之间委派它们。

## 用于更高吞吐量的 Worker 模式

启用 [FrankenPHP worker 模式](worker.md) 可以显着提高性能，
但你的应用必须适配以兼容此模式：
你需要创建一个 worker 脚本并确保应用没有内存泄漏。

## 避免在生产环境中使用 musl：优先选择 glibc 构建

官方 Docker 镜像的 Alpine Linux 变体和我们提供的默认二进制文件使用的是 [musl libc](https://musl.libc.org)。

众所周知，当使用这个替代 C 库而不是传统的 GNU 库时，PHP [更慢](https://gitlab.alpinelinux.org/alpine/aports/-/issues/14381)，
特别是在以 ZTS 模式（线程安全）编译时，这是 FrankenPHP 所必需的。在大量线程的环境中，差异可能非常显著。

另外，[一些 bug 只在使用 musl 时发生](https://github.com/php/php-src/issues?q=sort%3Aupdated-desc+is%3Aissue+is%3Aopen+label%3ABug+musl)。

在生产环境中，我们建议使用链接到 glibc 的 FrankenPHP，并使用适当的优化级别进行编译。

这可以通过使用 Debian Docker 镜像、使用[我们的维护者提供的 .deb、.rpm 或 .apk 包](https://pkgs.henderkes.com)，或通过[从源代码编译 FrankenPHP](compile.md) 来实现。

对于更精简或更安全的容器，你可能需要考虑[加固的 Debian 镜像](docker.md#hardening-images)而不是 Alpine。

## FrankenPHP 的 Go 运行时配置

FrankenPHP 是用 Go 编写的。

一般来说，Go 运行时不需要任何特殊配置，但在某些情况下，
特定的配置可以提高性能。

你可能想要将 `GODEBUG` 环境变量设置为 `cgocheck=0`（FrankenPHP Docker 镜像中的默认值）。

如果你在容器（Docker、Kubernetes、LXC...）中运行 FrankenPHP 并限制容器的可用内存，
请将 `GOMEMLIMIT` 环境变量设置为可用内存量。

有关更多详细信息，请[阅读
