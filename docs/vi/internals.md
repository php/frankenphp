---
title: "Cấu trúc bên trong FrankenPHP: thread, máy trạng thái và CGO"
description: Cách FrankenPHP vận hành bên trong với PHP ZTS thread pool, máy trạng thái Go, ranh giới CGO với PHP SAPI, tự động mở rộng và cô lập môi trường theo từng thread.
---

# Cấu trúc bên trong (Internals)

Tài liệu này giải thích kiến trúc nội bộ của FrankenPHP, tập trung vào quản lý thread, máy trạng thái (state machine) và ranh giới CGO giữa Go và C/PHP.

## Tổng quan kiến trúc FrankenPHP

FrankenPHP nhúng trực tiếp trình thông dịch PHP vào Go thông qua CGO. Mỗi phiên thực thi PHP chạy trên một POSIX thread thực sự (không phải goroutine) vì mô hình ZTS (Zend Thread Safety) của PHP yêu cầu điều đó. Go điều phối các thread này thông qua một máy trạng thái, trong khi tầng C xử lý vòng đời của PHP SAPI.

Các tầng chính bao gồm:

1. **Tầng Go** (các tệp `*.go` ở thư mục gốc như `frankenphp.go`, `phpthread.go`, `thread*.go`, `scaling.go`): Quản lý thread pool, định tuyến request, tự động mở rộng (auto-scaling)
2. **Tầng C** (`frankenphp.c`, `frankenphp.h`): Triển khai PHP SAPI, vòng lặp thực thi script, quản lý biến siêu toàn cục
3. **Máy trạng thái** (`internal/state/`): Đồng bộ hóa giữa các Go goroutine và các C thread

## Các loại thread của FrankenPHP

### Main thread (`phpmainthread.go`)

Thread PHP chính (`phpMainThread`) chịu trách nhiệm khởi tạo PHP runtime:

1. Áp dụng các ghi đè `php.ini`
2. Chụp bản sao của biến môi trường (`main_thread_env`) cho cơ chế cô lập môi trường (sandboxing)
3. Khởi động module PHP SAPI
4. Phát tín hiệu sẵn sàng (`Ready`) sang phía Go

Thread này duy trì hoạt động trong suốt vòng đời của máy chủ. Mọi thread khác chỉ được khởi chạy sau khi nó báo `Ready`.

### Thread thường (`threadregular.go`)

Xử lý các script PHP theo kiểu cổ điển (một request cho mỗi lần thực thi). Mỗi request thực hiện:

1. Nhận request qua `requestChan` hoặc `regularRequestChan` dùng chung
2. Trả về tên tệp script từ `beforeScriptExecution()`
3. Tầng C thực thi script PHP
4. `afterScriptExecution()` đóng ngữ cảnh request

### Worker thread (`threadworker.go`)

Giữ một script PHP sống xuyên suốt nhiều request. Script PHP gọi `frankenphp_handle_request()` bên trong một vòng lặp:

1. `beforeScriptExecution()` trả về tên tệp script worker
2. Tầng C bắt đầu thực thi script PHP
3. Script PHP gọi `frankenphp_handle_request()`, hàm này gọi sang `waitForWorkerRequest()` ở phía Go
4. Go chặn chờ đến khi có request tới, sau đó thiết lập ngữ cảnh request
5. Callback PHP xử lý request
6. `go_frankenphp_finish_worker_request()` dọn dẹp ngữ cảnh request
7. Script PHP quay lại bước 3

Sau khi script thoát, worker sẽ được khởi động lại ngay lập tức nếu trước đó nó đã từng chạm tới `frankenphp_handle_request()` ít nhất một lần (bất kể thoát bình thường hay do lỗi nghiêm trọng). Cơ chế lùi thời gian theo cấp số nhân (exponential backoff) chỉ áp dụng cho các lỗi khởi động liên tiếp khi script thoát trước khi kịp gọi `frankenphp_handle_request()`.

## Máy trạng thái thread của FrankenPHP

Mỗi thread có một `ThreadState` (định nghĩa trong `internal/state/state.go`) quản lý toàn bộ vòng đời của nó. Máy trạng thái sử dụng `sync.RWMutex` cho mọi chuyển đổi trạng thái và mô hình đăng ký theo channel để chặn chờ.

### Các trạng thái thread của FrankenPHP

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

Tập trạng thái đầy đủ được định nghĩa trong `internal/state/state.go`:

| Trạng thái             | Mô tả                                                                                          |
| ---------------------- | ---------------------------------------------------------------------------------------------- |
| `Reserved`             | Khe thread đã được cấp phát nhưng chưa khởi chạy. Có thể khởi chạy theo nhu cầu.               |
| `BootRequested`        | Yêu cầu khởi chạy đã được đưa vào hàng đợi (ví dụ từ main thread) nhưng POSIX thread chưa chạy. |
| `Booting`              | POSIX thread bên dưới đang khởi động.                                                          |
| `Inactive`             | Thread đang sống nhưng chưa được gán handler. Tiêu thụ bộ nhớ ở mức tối thiểu.                 |
| `Ready`                | Thread đã có handler và sẵn sàng nhận việc.                                                    |
| `ShuttingDown`         | Thread đang trong quá trình tắt.                                                               |
| `Done`                 | Thread đã tắt hoàn toàn. Chuyển lại về `Reserved` để có thể tái sử dụng.                       |
| `Restarting`           | Worker thread đang được khởi động lại (ví dụ qua admin API hoặc trình theo dõi tệp).           |
| `Yielding`             | Worker thread đã nhường quyền điều khiển và đang chờ được kích hoạt lại.                       |
| `Rebooting`            | Worker thread đang thoát vòng lặp C để khởi động lại ZTS toàn phần (ví dụ khi đạt `max_requests`). |
| `RebootReady`          | C thread đã thoát và trạng thái ZTS đã được dọn sạch, sẵn sàng tạo một C thread mới.           |
| `TransitionRequested`  | Một yêu cầu đổi handler đã được gửi từ phía Go.                                                |
| `TransitionInProgress` | C thread đã xác nhận tiếp nhận yêu cầu chuyển đổi.                                             |
| `TransitionComplete`   | Phía Go đã gắn handler mới xong.                                                               |

### Các thao tác chính của máy trạng thái

**`RequestSafeStateChange(nextState)`**: Cách chính để các goroutine bên ngoài yêu cầu chuyển trạng thái. Hàm này:

- Thành công nguyên tử từ `Ready` hoặc `Inactive` (dưới mutex)
- Trả về `false` ngay lập tức nếu đang ở `ShuttingDown`, `Done` hoặc `Reserved`
- Chặn chờ và thử lại từ mọi trạng thái khác, đợi tới khi về `Ready`, `Inactive` hoặc `ShuttingDown`

Điều này đảm bảo loại trừ tương hỗ (mutual exclusion): tại một thời điểm trên một thread, chỉ một trong các thao tác `shutdown()`, `setHandler()` hoặc `drainWorkerThreads()` có thể thành công.

**`WaitFor(states...)`**: Chặn chờ đến khi thread đạt một trong các trạng thái chỉ định. Dùng mô hình subscriber dựa trên channel để thông báo hiệu quả tới các bên đang chờ.

**`Set(nextState)`**: Chuyển trạng thái vô điều kiện. Được chính thread gọi (từ các C callback) để báo hiệu chuyển trạng thái.

**`CompareAndSwap(compareTo, swapTo)`**: Hoán đổi so sánh nguyên tử. Dùng trong quá trình khởi tạo lúc boot.

### Giao thức chuyển đổi handler

Khi một thread cần đổi handler (ví dụ từ inactive sang worker):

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

Giao thức này đảm bảo con trỏ handler không bao giờ bị đọc và ghi đồng thời.

### Giao thức khởi động lại worker

Khi các worker được khởi động lại (ví dụ thông qua admin API):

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

## Ranh giới CGO giữa Go và PHP

### Các hàm Go được xuất (Exported Go functions)

Mã C gọi sang các hàm Go thông qua CGO export. Các callback chính bao gồm:

| Hàm                                         | Thời điểm được gọi                                      |
| ------------------------------------------- | ------------------------------------------------------- |
| `go_frankenphp_before_script_execution`     | Vòng lặp C cần lấy script kế tiếp để thực thi           |
| `go_frankenphp_after_script_execution`      | Script PHP vừa thực thi xong                            |
| `go_frankenphp_worker_handle_request_start` | Hàm `frankenphp_handle_request()` của worker được gọi   |
| `go_frankenphp_finish_worker_request`       | Request handler của worker vừa trả về                   |
| `go_ub_write`                               | PHP xuất dữ liệu đầu ra (`echo`, v.v.)                  |
| `go_read_post`                              | PHP đọc body POST (`php://input`)                       |
| `go_read_cookies`                           | PHP đọc cookie                                          |
| `go_write_headers`                          | PHP gửi các response header                             |
| `go_sapi_flush`                             | PHP xả (flush) bộ đệm đầu ra                            |
| `go_log_attrs`                              | PHP ghi một bản ghi log có cấu trúc                     |

Tất cả các hàm này đều nhận tham số `threadIndex` để định danh thread đang gọi. Đây là một biến cục bộ theo thread trong C (`__thread uintptr_t thread_index`) được gán khi khởi tạo thread.

### Vòng lặp chính của C thread

Mỗi PHP thread chạy hàm `php_thread()` trong `frankenphp.c`:

```c
// frankenphp.c: vòng lặp thực thi script chính của php_thread()
while ((scriptName = go_frankenphp_before_script_execution(thread_index))) {
    php_request_startup();
    php_execute_script(&file_handle);
    php_request_shutdown();
    go_frankenphp_after_script_execution(thread_index, exit_status);
}
```

Các tình huống bailout (lỗi nghiêm trọng của PHP) được bắt bởi `zend_catch`, đánh dấu thread là không khỏe mạnh và ép dọn dẹp tài nguyên.

### Quản lý bộ nhớ qua ranh giới CGO

- **Chuỗi Go → C**: `C.CString()` cấp phát bằng `malloc()`. Phía C chịu trách nhiệm giải phóng (ví dụ `frankenphp_free_request_context()` giải phóng dữ liệu cookie).
- **Ghim chuỗi Go (Go string pinning)**: `phpThread` (trong `phpthread.go`) nhúng [`runtime.Pinner`](https://pkg.go.dev/runtime#Pinner) của Go. `thread.Pin()` / `thread.Unpin()` giữ vùng nhớ Go đang được C tham chiếu không bị di chuyển hoặc thu hồi mà không cần sao chép. Thread được bỏ ghim sau mỗi lần thực thi script.
- **Bộ nhớ PHP**: Được quản lý bởi trình quản lý bộ nhớ của Zend (`emalloc`/`efree`). Tự động giải phóng khi kết thúc request.

## Tự động mở rộng thread của FrankenPHP

FrankenPHP có thể tự động điều chỉnh số lượng PHP thread dựa trên nhu cầu thực tế (`scaling.go`).

### Cấu hình tự động mở rộng

- `num_threads`: Số thread khởi chạy lúc khởi động cho các request không do worker phục vụ; các worker thread được tính thêm riêng
- `max_threads`: Tổng số thread tối đa được phép chạy, bao gồm cả worker và các thread mở rộng tự động

### Mở rộng tăng (Upscaling)

Một goroutine chuyên biệt đọc từ channel không đệm `scaleChan`:

1. Một request handler không tìm được thread rảnh
2. Nó gửi ngữ cảnh request vào `scaleChan`
3. Goroutine mở rộng kiểm tra:
   - Request đã phải chờ đủ lâu chưa? (tối thiểu 5ms)
   - Mức sử dụng CPU có dưới ngưỡng cho phép không? (80%)
   - Đã chạm giới hạn thread chưa?
4. Nếu vượt qua tất cả điều kiện, một thread mới được khởi chạy và gán xử lý

### Thu hẹp giảm (Downscaling)

Một goroutine riêng biệt kiểm tra định kỳ (mỗi 5 giây) để tìm các thread mở rộng tự động đang nhàn rỗi. Các thread ở trạng thái `Ready` nhàn rỗi lâu hơn `maxIdleTime` (mặc định 5 giây) sẽ được chuyển sang `Inactive` (tối đa 10 thread mỗi chu kỳ). Chúng không bị dừng hoàn toàn: thực tế đã có nhánh mã thực hiện việc đó, nhưng hiện bị tắt vì một số PECL extension bị rò rỉ bộ nhớ và ngăn thread tắt sạch sẽ.

## Cô lập môi trường theo từng thread

FrankenPHP cô lập các biến môi trường theo từng thread:

1. Lúc khởi động, main thread chụp bản sao `os.Environ()` vào `main_thread_env` (một `HashTable` của PHP).
2. `$_SERVER` được tạo từ bản sao của `main_thread_env` cộng thêm các biến riêng của request (trong `frankenphp_register_server_vars`). Nó được dựng lại cho mọi request, kể cả từng vòng lặp trong script worker.
3. `$_ENV` được nạp từ cùng bản chụp đó thông qua hook `php_import_environment_variables` của PHP. Ở chế độ thường, việc này diễn ra mỗi lần thực thi script; ở chế độ worker, nó chỉ diễn ra một lần khi script worker khởi động và **không** được dựng lại giữa các request của worker, đó là lý do các thay đổi trên `$_ENV` bị rò rỉ giữa các request (xem [Chế độ worker](worker.md)).
4. `frankenphp_getenv()` tra cứu biến theo các lớp cục bộ của thread và lấy kết quả khớp đầu tiên: `sandboxed_env` (các giá trị ghi và xóa bởi `putenv()`), `prepared_env` (biến `env` của request hiện tại, được giải phóng sau mỗi request của worker), `worker_env` (biến `env` của script worker, giữ suốt mọi request của nó), cuối cùng là `main_thread_env`. Các lệnh ghi `putenv()` chỉ tác động lên `sandboxed_env` và **không bao giờ** thay đổi biến môi trường OS toàn cục của tiến trình, nên một giá trị đặt trong request này không hiển thị với phía Go/Caddy, các tiến trình con (`proc_open`, `exec`, ...) hay các thread khác. Cách này cũng tránh được race condition trên biến môi trường C toàn cục.
5. `reset_sandboxed_environment()` giải phóng `sandboxed_env` sau mỗi lần thực thi script PHP. Ở chế độ thường là sau từng request; ở chế độ worker chỉ chạy khi chính script worker thoát, do đó các lệnh ghi `putenv()` vẫn hiển thị với các request worker tiếp theo trên cùng thread cho đến khi script khởi động lại.

## Luồng xử lý request (chế độ thường)

1. HTTP request đến Caddy
2. Caddy module của FrankenPHP phân giải đường dẫn script PHP
3. Một `frankenPHPContext` được tạo kèm thông tin request và script
4. Context được gửi tới một thread thường đang rảnh qua `requestChan`
5. Hàm `beforeScriptExecution()` của thread trả về tên tệp script
6. Tầng C thực thi script PHP
7. Trong lúc thực thi, các Go callback xử lý I/O (`go_ub_write`, `go_read_post`, v.v.)
8. Sau khi thực thi xong, `afterScriptExecution()` báo hiệu hoàn tất
9. Response được gửi về client

## Luồng xử lý request (chế độ worker)

1. HTTP request đến Caddy
2. Caddy module của FrankenPHP phân giải worker phù hợp cho request này
3. Một `frankenPHPContext` được tạo
4. Context được gửi tới `requestChan` của worker hoặc `requestChan` của một thread cụ thể
5. Hàm `waitForWorkerRequest()` của worker thread tiếp nhận context
6. Callback `frankenphp_handle_request()` của PHP được gọi
7. Sau khi callback trả về, `go_frankenphp_finish_worker_request()` dọn dẹp ngữ cảnh
8. Worker quay lại vòng lặp chờ tại `waitForWorkerRequest()`
