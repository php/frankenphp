---
title: FrankenPHP 内部机制：线程、状态机和 CGO
description: FrankenPHP 的内部工作原理：PHP ZTS 线程池、Go 状态机、与 PHP SAPI 的 CGO 边界、自动扩展以及每线程环境沙箱。
---

# 内部机制

本文档介绍 FrankenPHP 的内部架构，重点关注线程管理、状态机以及 Go 与 C/PHP 之间的 CGO 边界。

## FrankenPHP 架构概述

FrankenPHP 通过 CGO 将 PHP 解释器直接嵌入 Go 中。每次 PHP 执行都在真正的 POSIX 线程（而非 goroutine）上运行，因为 PHP 的 ZTS（Zend 线程安全）模型要求如此。Go 通过状态机编排这些线程，而 C 负责处理 PHP SAPI 的生命周期。

主要的层次如下：

1. **Go 层**（顶层 `*.go` 文件，例如 `frankenphp.go`、`phpthread.go`、`thread*.go`、`scaling.go`）：线程池管理、请求路由、自动扩展
2. **C 层**（`frankenphp.c`、`frankenphp.h`）：PHP SAPI 实现、脚本执行循环、超全局变量管理
3. **状态机**（`internal/state/`）：Go goroutine 与 C 线程之间的同步

## FrankenPHP 线程类型

### 主线程（`phpmainthread.go`）

PHP 主线程（`phpMainThread`）初始化 PHP 运行时：

1. 应用 `php.ini` 覆盖项
2. 对环境进行快照（`main_thread_env`），用于沙箱
3. 启动 PHP SAPI 模块
4. 向 Go 端发出就绪信号

它在服务器的整个生命周期内保持存活。所有其他线程都在它发出 `Ready` 信号之后启动。

### 常规线程（`threadregular.go`）

处理每次调用对应一个请求的经典 PHP 脚本。对于每个请求：

1. 通过 `requestChan` 或共享的 `regularRequestChan` 接收请求
2. 从 `beforeScriptExecution()` 返回脚本文件名
3. C 层执行 PHP 脚本
4. `afterScriptExecution()` 关闭请求上下文

### Worker 线程（`threadworker.go`）

使 PHP 脚本在多个请求之间保持存活。PHP 脚本在循环中调用 `frankenphp_handle_request()`：

1. `beforeScriptExecution()` 返回 worker 脚本文件名
2. C 层开始执行 PHP 脚本
3. PHP 脚本调用 `frankenphp_handle_request()`，后者在 Go 中调用 `waitForWorkerRequest()`
4. Go 阻塞直到有请求到达，然后设置请求上下文
5. PHP 回调处理请求
6. `go_frankenphp_finish_worker_request()` 清理请求上下文
7. PHP 脚本循环回到第 3 步

脚本退出后，如果 worker 至少到达过一次 `frankenphp_handle_request()`，则会立即重启（无论是正常退出还是由致命错误导致）。指数退避仅应用于连续的启动失败，即脚本在到达 `frankenphp_handle_request()` 之前就已退出的情况。

## FrankenPHP 线程状态机

每个线程都有一个 `ThreadState`（定义在 `internal/state/state.go` 中），用于管理其生命周期。状态机对所有状态转换使用 `sync.RWMutex`，并使用基于 channel 的订阅者模式实现阻塞等待。

### FrankenPHP 线程状态

```text
Lifecycle:        Reserved → BootRequested → Booting → Inactive → Ready ⇄ (processing)
                                                                    ↓
Shutdown:                                                     ShuttingDown → Done → Reserved
                                                                    ↑
Restart (admin/watcher):                                      Restarting → Yielding → Ready
                                                                    ↑
ZTS reboot (max_requests):                                    Rebooting → RebootReady → Ready
                                                                    ↑
Handler transition:                                       TransitionRequested → TransitionInProgress → TransitionComplete
```

完整的状态集合定义在 `internal/state/state.go` 中：

| 状态                   | 描述                                                                        |
| ---------------------- | --------------------------------------------------------------------------- |
| `Reserved`             | 线程槽位已分配但尚未启动。可按需启动。                                      |
| `BootRequested`        | 启动已排队（例如由主线程发起），但 POSIX 线程尚未启动。                     |
| `Booting`              | 底层 POSIX 线程正在启动。                                                   |
| `Inactive`             | 线程处于存活状态，但未分配处理程序。内存占用极小。                          |
| `Ready`                | 线程拥有处理程序，并已准备好接受工作。                                      |
| `ShuttingDown`         | 线程正在关闭。                                                              |
| `Done`                 | 线程已完全关闭。会转换回 `Reserved` 以便重用。                              |
| `Restarting`           | Worker 线程正在重启（例如通过管理 API 或文件监视器）。                      |
| `Yielding`             | Worker 线程已让出控制权，正在等待重新激活。                                 |
| `Rebooting`            | Worker 线程正在退出 C 循环以进行完整的 ZTS 重启（例如 `max_requests`）。    |
| `RebootReady`          | C 线程已退出且 ZTS 状态已清理，可以生成新的 C 线程。                        |
| `TransitionRequested`  | Go 端已请求更改处理程序。                                                   |
| `TransitionInProgress` | C 线程已确认转换请求。                                                      |
| `TransitionComplete`   | Go 端已安装新的处理程序。                                                   |

### 关键的状态机操作

**`RequestSafeStateChange(nextState)`**：外部 goroutine 请求状态变更的主要方式。它：

- 从 `Ready` 或 `Inactive` 原子地成功（在互斥锁保护下）
- 从 `ShuttingDown`、`Done` 或 `Reserved` 立即返回 `false`
- 从任何其他状态阻塞并重试，等待 `Ready`、`Inactive` 或 `ShuttingDown`

这保证了互斥：对于给定的线程，`shutdown()`、`setHandler()` 或 `drainWorkerThreads()` 中同一时间只有一个能够成功。

**`WaitFor(states...)`**：阻塞直到线程到达指定状态之一。使用基于 channel 的订阅者模式，因此等待者能够得到高效通知。

**`Set(nextState)`**：无条件的状态变更。由线程自身（通过 C 回调）使用，以发出状态转换信号。

**`CompareAndSwap(compareTo, swapTo)`**：原子的比较并交换。用于启动初始化。

### 处理程序转换协议

当线程需要更改其处理程序时（例如从非活动状态变为 worker）：

```text
Go side (setHandler)           C side (PHP thread)
─────────────────              ─────────────────
RequestSafeStateChange(
  TransitionRequested)
close(drainChan)
                               detects drain
                               Set(TransitionInProgress)
WaitFor(TransitionInProgress)
  → unblocked                  WaitFor(TransitionComplete)
handler = newHandler
drainChan = make(chan struct{})
Set(TransitionComplete)
                                 → unblocked
                               newHandler.beforeScriptExecution()
```

该协议确保处理程序指针永远不会被并发读写。

### Worker 重启协议

当 worker 重启时（例如通过管理 API）：

```text
Go side (RestartWorkers)       C side (worker thread)
─────────────────              ─────────────────
RequestSafeStateChange(
  Restarting)
close(drainChan)
                               detects drain in waitForWorkerRequest()
                               returns false → PHP script exits
                               beforeScriptExecution():
                                 state is Restarting →
                                 Set(Yielding)
WaitFor(Yielding)
  → unblocked                    WaitFor(Ready, ShuttingDown)
drainChan = make(chan struct{})
Set(Ready)
                                 → unblocked
                               beforeScriptExecution() recurse:
                                 state is Ready → normal execution
```

## Go 与 PHP 之间的 CGO 边界

### 导出的 Go 函数

C 代码通过 CGO 导出调用 Go 函数。主要的回调如下：

| 函数                                        | 调用时机                                        |
| ------------------------------------------- | ----------------------------------------------- |
| `go_frankenphp_before_script_execution`     | C 循环需要下一个要执行的脚本                    |
| `go_frankenphp_after_script_execution`      | PHP 脚本已执行完毕                              |
| `go_frankenphp_worker_handle_request_start` | Worker 的 `frankenphp_handle_request()` 被调用  |
| `go_frankenphp_finish_worker_request`       | Worker 请求处理程序已返回                       |
| `go_ub_write`                               | PHP 产生输出（`echo` 等）                       |
| `go_read_post`                              | PHP 读取 POST 请求体（`php://input`）           |
| `go_read_cookies`                           | PHP 读取 cookie                                 |
| `go_write_headers`                          | PHP 发送响应头                                  |
| `go_sapi_flush`                             | PHP 刷新输出                                    |
| `go_log_attrs`                              | PHP 记录结构化消息                              |

所有这些函数都会接收一个 `threadIndex` 参数，用于标识调用线程。它是 C 中的线程局部变量（`__thread uintptr_t thread_index`），在线程初始化期间设置。

### C 线程主循环

每个 PHP 线程都运行 `frankenphp.c` 中的 `php_thread()`：

```c
// frankenphp.c：php_thread() 主脚本执行循环
while ((scriptName = go_frankenphp_before_script_execution(thread_index))) {
    php_request_startup();
    php_execute_script(&file_handle);
    php_request_shutdown();
    go_frankenphp_after_script_execution(thread_index, exit_status);
}
```

Bailout（PHP 致命错误）由 `zend_catch` 捕获，它会将线程标记为不健康并强制清理。

### 跨 CGO 边界的内存管理

- **Go → C 字符串**：`C.CString()` 使用 `malloc()` 分配内存。C 端负责释放（例如，`frankenphp_free_request_context()` 释放 cookie 数据）。
- **Go 字符串固定**：`phpThread`（位于 `phpthread.go`）内嵌了 Go 的 [`runtime.Pinner`](https://pkg.go.dev/runtime#Pinner)。`thread.Pin()` / `thread.Unpin()` 使 C 所引用的 Go 内存保持存活，而无需复制。每次脚本执行后都会取消对线程的固定。
- **PHP 内存**：由 Zend 的内存管理器（`emalloc`/`efree`）管理。在请求关闭时自动释放。

## FrankenPHP 线程自动扩展

FrankenPHP 可以根据需求自动扩展 PHP 线程的数量（`scaling.go`）。

### 自动扩展配置

- `num_threads`：启动时为处理不由 worker 服务的请求而启动的线程数，worker 线程另外计算
- `max_threads`：允许的最大线程数，包括 worker 和自动扩展的线程

### 扩容

一个专用的 goroutine 从无缓冲的 `scaleChan` 中读取：

1. 请求处理程序找不到可用的线程
2. 它将请求上下文发送到 `scaleChan`
3. 负责扩展的 goroutine 检查：
   - 请求停滞的时间是否足够长？（最少 5ms）
   - CPU 使用率是否低于阈值？（80%）
   - 是否已达到线程限制？
4. 如果所有检查都通过，则启动并分配一个新线程

### 缩容

另一个独立的 goroutine 会定期（每 5 秒）检查空闲的自动扩展线程。处于 `Ready` 状态且空闲时间超过 `maxIdleTime`（默认 5s）的线程会被转换为 `Inactive`（每个周期最多 10 个）。它们不会被完全停止：虽然存在相应的代码路径，但目前已禁用，因为某些 PECL 扩展会泄漏内存，导致线程无法干净地关闭。

## 每线程环境沙箱

FrankenPHP 按线程对环境变量进行沙箱隔离：

1. 启动时，主线程将 `os.Environ()` 快照到 `main_thread_env`（一个 PHP `HashTable`）中。
2. `$_SERVER` 由 `main_thread_env` 的副本加上特定于请求的变量构建而成（在 `frankenphp_register_server_vars` 中）。它会为每个请求重新构建，包括 worker 脚本的每次迭代。
3. `$_ENV` 通过 PHP 的 `php_import_environment_variables` 钩子从同一快照填充。在常规模式下，每次脚本执行时填充一次；在 worker 模式下，仅在 worker 脚本启动时填充一次，并且**不会**在 worker 请求之间重新构建，这就是对 `$_ENV` 的写入会在请求之间泄漏的原因（参见 [Worker 模式](worker.md)）。
4. `frankenphp_getenv()` 在线程局部的各层中查找变量，以第一个匹配项为准：`sandboxed_env`（`putenv()` 的写入和取消设置）、`prepared_env`（当前请求的 `env`，在每个 worker 请求后释放）、`worker_env`（worker 脚本的 `env`，在其所有请求期间保留），然后是 `main_thread_env`。`putenv()` 的写入仅落在 `sandboxed_env` 中，**绝不会**修改进程全局的操作系统环境，因此一个请求设置的值对 Go/Caddy 端、子进程（`proc_open`、`exec` 等）或其他线程都不可见。这也避免了对全局 C 环境的竞争。
5. `reset_sandboxed_environment()` 在每次 PHP 脚本执行后释放 `sandboxed_env`。在常规模式下，这意味着每个请求释放一次；在 worker 模式下，它仅在 worker 脚本自身退出时运行，因此在脚本重启之前，`putenv()` 的写入对同一线程上的后续 worker 请求可见。

## 请求流程（常规模式）

1. HTTP 请求到达 Caddy
2. FrankenPHP 的 Caddy 模块解析 PHP 脚本路径
3. 使用请求和脚本信息创建 `frankenPHPContext`
4. 上下文通过 `requestChan` 发送到可用的常规线程
5. 线程的 `beforeScriptExecution()` 返回脚本文件名
6. C 层执行 PHP 脚本
7. 执行期间，Go 回调处理 I/O（`go_ub_write`、`go_read_post` 等）
8. 执行后，`afterScriptExecution()` 发出完成信号
9. 响应被发送到客户端

## 请求流程（worker 模式）

1. HTTP 请求到达 Caddy
2. FrankenPHP 的 Caddy 模块为该请求解析 worker
3. 创建 `frankenPHPContext`
4. 上下文被发送到 worker 的 `requestChan` 或特定线程的 `requestChan`
5. Worker 线程的 `waitForWorkerRequest()` 接收它
6. 调用 PHP 的 `frankenphp_handle_request()` 回调
7. 回调返回后，`go_frankenphp_finish_worker_request()` 进行清理
8. Worker 循环回到 `waitForWorkerRequest()`
