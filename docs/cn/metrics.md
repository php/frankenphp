---
title: FrankenPHP 线程和 worker 的 Prometheus 指标
description: FrankenPHP 通过 Caddy 公开的 Prometheus 兼容指标列表，涵盖 PHP 线程、worker、请求时间、队列深度、崩溃和重启。
---

# 指标

> [!TIP]
> 有关包括实时仪表盘和生产环境监控在内的完整可观测性设置，请参阅[可观测性](observability.md)页面。

## Prometheus 导出

当启用 [Caddy 指标](https://caddyserver.com/docs/metrics) 时，FrankenPHP 公开以下指标：

- `frankenphp_total_threads`：已启动的 PHP 线程数，包括通过自动扩展添加的线程。
- `frankenphp_busy_threads`：当前正在处理请求的 PHP 线程数（运行中的 worker 始终占用一个线程）。
- `frankenphp_queue_depth`：常规排队请求的数量。
- `frankenphp_total_workers{worker="[worker_name]"}`：worker 的总数。
- `frankenphp_busy_workers{worker="[worker_name]"}`：当前正在处理请求的 worker 数量。
- `frankenphp_worker_request_time{worker="[worker_name]"}`：所有 worker 处理请求所花费的时间。
- `frankenphp_worker_request_count{worker="[worker_name]"}`：所有 worker 处理的请求数量。
- `frankenphp_ready_workers{worker="[worker_name]"}`：至少调用过一次 `frankenphp_handle_request` 的 worker 数量。
- `frankenphp_worker_crashes{worker="[worker_name]"}`：worker 意外终止的次数。
- `frankenphp_worker_restarts{worker="[worker_name]"}`：worker 被故意重启的次数。
- `frankenphp_worker_queue_depth{worker="[worker_name]"}`：排队请求的数量。
- `frankenphp_opcache_restarts{reason="[reason]"}`：（实验性）已安排的 opcache 共享内存重启次数，按原因（`oom`、`hash`、`manual`）划分。需要 PHP 8.4 及更高版本。

对于 worker 指标，`[worker_name]` 占位符被 Caddyfile 中的 worker 名称替换，否则将使用 worker 文件的绝对路径。

当 opcache 的缓存已满，且其中因失效而浪费的比例超过 `opcache.max_wasted_percentage` 时，opcache 会安排一次重启。重启在下一个请求开始时执行；在此之前缓存处于关闭状态，而正在运行的 PHP 线程可能仍在引用旧内存，这可能导致进程崩溃。该计数器应保持为零：请提高 `opcache.memory_consumption`、`opcache.max_accelerated_files` 或 `opcache.max_wasted_percentage`。`manual` 不应出现，因为 FrankenPHP 会覆盖 `opcache_reset()`。每次重启也会记录到日志中。一旦 opcache 能在 ZTS 下安全地处理重启，此指标将被移除。

## 线程状态端点

FrankenPHP 通过 [Caddy 管理 API](https://caddyserver.com/docs/api) 公开 `/frankenphp/threads` 端点。
它返回所有活动 PHP 线程的 JSON 快照，可用于调试和构建可观测性工具。

```console
curl -s http://localhost:2019/frankenphp/threads | jq .
```

### 响应格式

该端点返回具有以下结构的 JSON 对象：

```json
{
    "ThreadDebugStates": [
        {
            "Index": 0,
            "Name": "worker-/path/to/worker.php",
            "State": "ready",
            "IsWaiting": true,
            "IsBusy": false,
            "WaitingSinceMilliseconds": 1234,
            "CurrentURI": "",
            "CurrentMethod": "",
            "RequestStartedAt": 0,
            "RequestCount": 42,
            "MemoryUsage": 2097152
        }
    ],
    "ReservedThreadCount": 3
}
```

### 字段

| 字段 | 类型 | 描述 |
|---|---|---|
| `ReservedThreadCount` | integer | 为自动扩展保留但尚未激活的线程数。 |

`ThreadDebugStates` 中的每个条目包含：

| 字段 | 类型 | 描述 |
|---|---|---|
| `Index` | integer | 线程的索引。 |
| `Name` | string | 线程的名称（例如 worker 文件路径）。 |
| `State` | string | 线程的内部状态（例如 `ready`、`shutting down`）。 |
| `IsWaiting` | boolean | 线程是否正在等待请求。 |
| `IsBusy` | boolean | 线程当前是否正在处理请求。 |
| `WaitingSinceMilliseconds` | integer | 线程已空闲的时长（以毫秒为单位）。如果线程繁忙，则为 `0`。 |
| `CurrentURI` | string | 当前正在处理的 URI。如果线程空闲，则为空。 |
| `CurrentMethod` | string | 当前请求的 HTTP 方法（例如 `GET`、`POST`）。如果线程空闲，则为空。 |
| `RequestStartedAt` | integer | 当前请求开始时的 Unix 时间戳（以毫秒为单位）。如果线程空闲，则为 `0`。 |
| `RequestCount` | integer | 该线程自启动以来处理的请求总数。 |
| `MemoryUsage` | integer | 线程当前的 PHP 内存使用量（以字节为单位）。 |
