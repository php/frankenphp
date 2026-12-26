---
title: FrankenPHP Prometheus metrics for threads and workers
description: Danh sách các metrics tương thích Prometheus do FrankenPHP cung cấp qua Caddy, bao gồm PHP thread, worker, thời gian xử lý request, độ sâu hàng đợi, sự cố và số lần khởi động lại.
---

# Metrics

> [!TIP]
> Để thiết lập hệ thống quan sát đầy đủ bao gồm bảng điều khiển thời gian thực và giám sát production, hãy xem trang [Observability](observability.md).

## Prometheus Export

Khi [metrics của Caddy](https://caddyserver.com/docs/metrics) được bật, FrankenPHP xuất các metrics sau:

- `frankenphp_total_threads`: Số lượng PHP thread đã khởi động, bao gồm cả những thread được thêm vào bởi tính năng tự động mở rộng quy mô.
- `frankenphp_busy_threads`: Số PHP thread hiện đang xử lý request (các worker đang chạy luôn chiếm một thread).
- `frankenphp_queue_depth`: Số lượng request thông thường đang nằm trong hàng đợi.
- `frankenphp_total_workers{worker="[worker_name]"}`: Tổng số worker.
- `frankenphp_busy_workers{worker="[worker_name]"}`: Số worker hiện đang xử lý request.
- `frankenphp_worker_request_time{worker="[worker_name]"}`: Tổng thời gian xử lý request của tất cả worker.
- `frankenphp_worker_request_count{worker="[worker_name]"}`: Tổng số request đã được xử lý bởi tất cả worker.
- `frankenphp_ready_workers{worker="[worker_name]"}`: Số worker đã gọi `frankenphp_handle_request` ít nhất một lần.
- `frankenphp_worker_crashes{worker="[worker_name]"}`: Số lần một worker bị dừng đột ngột ngoài ý muốn.
- `frankenphp_worker_restarts{worker="[worker_name]"}`: Số lần một worker được khởi động lại có chủ đích.
- `frankenphp_worker_queue_depth{worker="[worker_name]"}`: Số lượng request đang chờ trong hàng đợi.
- `frankenphp_opcache_restarts{reason="[reason]"}`: (thử nghiệm) Số lần lên lịch khởi động lại bộ nhớ dùng chung của opcache, phân loại theo lý do (`oom`, `hash`, `manual`). Hỗ trợ PHP 8.4 trở lên.

Với các metrics của worker, phần giữ chỗ `[worker_name]` được thay thế bằng tên worker trong Caddyfile, nếu không thì đường dẫn tuyệt đối của tệp worker sẽ được sử dụng.

opcache lên lịch khởi động lại khi bộ nhớ đệm của nó đầy và hơn `opcache.max_wasted_percentage` dung lượng bị lãng phí do việc hủy hợp lệ (invalidations). Quá trình khởi động lại chạy ở lần bắt đầu request tiếp theo; việc lưu đệm sẽ tắt cho đến lúc đó, và các PHP thread đang chạy vẫn có thể tham chiếu đến bộ nhớ cũ, điều này có thể làm sập tiến trình. Bộ đếm này nên giữ ở mức bằng không: hãy tăng `opcache.memory_consumption`, `opcache.max_accelerated_files` hoặc `opcache.max_wasted_percentage`. `manual` không bao giờ được xuất hiện, FrankenPHP ghi đè `opcache_reset()`. Mỗi lần khởi động lại cũng được ghi lại trong nhật ký. Metric này sẽ bị loại bỏ sau khi opcache xử lý các lần khởi động lại một cách an toàn dưới ZTS.

## Threads State Endpoint

FrankenPHP cung cấp endpoint `/frankenphp/threads` thông qua [Caddy admin API](https://caddyserver.com/docs/api).
Nó trả về một bản snapshot JSON của tất cả các PHP thread đang hoạt động, rất hữu ích cho việc gỡ lỗi và xây dựng các công cụ quan sát.

```console
curl -s http://localhost:2019/frankenphp/threads | jq .
```

### Định dạng phản hồi

Endpoint trả về một đối tượng JSON với cấu trúc sau:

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

### Các trường

| Trường | Kiểu dữ liệu | Mô tả |
|---|---|---|
| `ReservedThreadCount` | integer | Số lượng thread được dành riêng cho tính năng tự động mở rộng quy mô chưa hoạt động. |

Mỗi mục trong `ThreadDebugStates` chứa:

| Trường | Kiểu dữ liệu | Mô tả |
|---|---|---|
| `Index` | integer | Chỉ mục của thread. |
| `Name` | string | Tên của thread (ví dụ: đường dẫn tệp worker). |
| `State` | string | Trạng thái nội bộ của thread (ví dụ: `ready`, `shutting down`). |
| `IsWaiting` | boolean | Liệu thread có đang chờ một request hay không. |
| `IsBusy` | boolean | Liệu thread có đang xử lý một request hay không. |
| `WaitingSinceMilliseconds` | integer | Thời gian thread đã ở trạng thái nhàn rỗi, tính bằng mili giây. `0` nếu thread đang bận. |
| `CurrentURI` | string | URI hiện đang được xử lý. Trống nếu thread đang nhàn rỗi. |
| `CurrentMethod` | string | Phương thức HTTP của request hiện tại (ví dụ: `GET`, `POST`). Trống nếu thread đang nhàn rỗi. |
| `RequestStartedAt` | integer | Dấu thời gian Unix tính bằng mili giây khi request hiện tại bắt đầu. `0` nếu thread đang nhàn rỗi. |
| `RequestCount` | integer | Tổng số request mà thread này đã xử lý kể từ khi khởi động. |
| `MemoryUsage` | integer | Lượng bộ nhớ PHP hiện tại của thread, tính bằng byte. |
