---
title: 将 FrankenPHP 用作 Go 库
description: 使用 FrankenPHP 库将 PHP 嵌入任何 Go 程序，通过 net/http 提供 PHP 脚本服务，并将 worker 的作用域限定到服务器实例。
---

# 将 FrankenPHP 用作 Go 库

FrankenPHP 不仅仅是一个 Caddy 模块：它还可以作为库嵌入到任何 Go 程序中，通过 `net/http` 执行 PHP 脚本。

编译要求与[从源码构建 FrankenPHP](compile.md) 相同：使用 embed SAPI 构建并启用 ZTS 的 PHP，以及匹配的 CGO 标志。

## 开始

创建一个 `Server`，在初始化 FrankenPHP 时注册它，并将其用作 `http.Handler`。

最小示例请参阅 [https://pkg.go.dev](https://pkg.go.dev/github.com/dunglas/frankenphp#example-ServeHTTP)

`NewServer()` 接受文档根目录，后跟以下选项：

- `WithServerName()`：用于将 worker、指标和日志归属到该服务器的便于阅读的名称（注册时默认为 `server_<idx>`）
- `WithServerSplitPath()`：路径分割后缀（默认为 `[".php"]`）
- `WithServerEnv()`：对每个请求都可用的环境变量
- `WithServerLogger()`：要使用的 `*slog.Logger`（默认为全局日志记录器）

`Init()` 启动 PHP 运行时，必须在处理请求之前恰好调用一次；`Shutdown()` 则将其停止。`Validate()` 接受相同的选项，并报告 `Init()` 是否会接受这些选项，但不会启动任何内容：替换正在运行的配置的宿主程序应在停止现有配置之前调用它，因为 `Init()` 只有在先前的运行时消失后才会报告声明错误。在 `Init()` 之前或 `Shutdown()` 之后调用 `Server.ServeHTTP()` 会返回 `ErrNotRunning`。在 `Shutdown()` 之后，可以将同一个 `*Server` 再次传递给 `Init()`，例如用于重新加载配置。

## 多个服务器

可以同时注册多个服务器，每个服务器都有自己的文档根目录、环境和日志记录器。这与 Caddyfile 中多个 `php_server` 块的作用相同：

```go
// 注册两个具有独立文档根目录的服务器
api, _ := frankenphp.NewServer("api/public/")
admin, _ := frankenphp.NewServer("admin/public/")

err := frankenphp.Init(
	frankenphp.WithServer(api),
	frankenphp.WithServer(admin),
)
```

通过 `api.ServeHTTP()` 处理的请求只能看到该服务器的配置（以及 worker，见下文）。

## Worker

[Worker 脚本](worker.md)使用 `WithWorkers()` 声明。可以使用 `WithWorkerServerScope()` 将 worker 的作用域限定到某个服务器：只有由该服务器实例处理的请求才会到达该 worker。请求按脚本路径匹配，或通过使用 `WithWorkerMatcher()` 注册的自定义匹配器进行匹配：

```go
// 将 worker 的作用域限定到服务器
server, _ := frankenphp.NewServer("public/")

err := frankenphp.Init(
	frankenphp.WithServer(server),
	frankenphp.WithWorkers("app", "public/index.php", 4,
		frankenphp.WithWorkerServerScope(server),
	),
	frankenphp.WithWorkers("api", "public/api.php", 2,
		frankenphp.WithWorkerServerScope(server),
		frankenphp.WithWorkerMatcher(func(r *http.Request) bool {
			return strings.HasPrefix(r.URL.Path, "/api/")
		}),
	),
)
```

未指定服务器作用域的 worker 是全局的：它们在任何服务器上都按文件路径匹配。由于全局 worker 没有可供匹配的请求集合，因此将 `WithWorkerMatcher()` 与全局 worker 结合使用属于配置错误，`Init()` 会拒绝它。

## 按请求设置的选项

`Server.ServeHTTP()` 接受 `RequestOption`，用于针对单个请求覆盖服务器配置，例如 `WithRequestDocumentRoot()`、`WithRequestSplitPath()`、`WithRequestEnv()` 或 `WithRequestLogger()`。

## 与引入 Server 之前的 API 的兼容性

包级函数 `frankenphp.ServeHTTP()` 无需注册任何服务器即可继续使用：使用 `frankenphp.NewRequestWithContext()` 准备的请求会在承载全局配置的内部后备服务器上执行。新代码应优先使用显式的 `Server` 实例。
