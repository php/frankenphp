---
title: 使用 Caddyfile、php.ini 和环境变量配置 FrankenPHP
description: 通过 Caddyfile、JSON 或环境变量配置 FrankenPHP 和 Caddy，包括 PHP 运行时调优、工作进程模式、文件监控和模块选项。
---

# 配置

FrankenPHP、Caddy 以及 [Mercure](mercure.md) 和 [Vulcain](https://vulcain.rocks) 模块可以使用 [Caddy 支持的格式](https://caddyserver.com/docs/getting-started#your-first-config) 进行配置。

最常见的格式是 `Caddyfile`，它是一种简单、易读的文本格式。
默认情况下，FrankenPHP 会在当前目录中查找 `Caddyfile`。
你可以使用 `-c` 或 `--config` 选项指定自定义路径。

以下是用于服务 PHP 应用程序的最小 `Caddyfile
