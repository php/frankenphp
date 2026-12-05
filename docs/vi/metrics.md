---
title: Metrics Prometheus của FrankenPHP cho thread và worker
description: Danh sách các metrics tương thích Prometheus do FrankenPHP cung cấp qua Caddy, bao gồm PHP thread, worker, thời gian xử lý request, độ sâu hàng đợi, sự cố và số lần khởi động lại.
---

# Metrics

> [!TIP]
> Để thiết lập hệ thống quan sát đầy đủ bao gồm bảng điều khiển thời gian thực và giám sát production, hãy xem trang [Khả năng quan sát (Observability)](observability.md).

## Xuất metrics Prometheus

Khi [metrics của Caddy](https://caddyserver.com/docs/metrics) được bật, FrankenPHP xuất các metrics sau:

- `frankenphp_total_threads`: Tổng số PHP thread.
- `frankenphp_busy_threads`: Số PHP thread hiện đang xử lý request (các worker đang chạy luôn chiếm một thread).
- `frankenphp_queue_depth`: Số lượng request thông thường đang nằm trong hàng đợi.
- `frankenphp_total_workers{worker="[worker_name]"}`: Tổng số worker.
- `frankenphp_busy_workers{worker="[worker_name]"}`: Số worker hiện đang xử lý request.
- `frankenphp_worker_request_time{worker="[worker_name]"}`: Tổng thời gian xử lý request của tất cả worker.
- `frankenphp_worker_request_count{worker="[worker_name]"}`: Tổng số request đã được xử lý bởi tất cả worker.
- `frankenphp_ready_workers{worker="[worker_name]"}`: Số worker đã gọi `frankenphp_handle_request` ít nhất một lần.
- `frankenphp_worker_crashes{worker="[worker_name]"}`: Số lần một worker bị dừng đột ngột ngoài ý muốn.
- `frankenphp_worker_restarts{worker="[worker_name]"}`: Số lần một worker được khởi động lại có chủ đích.
- `frankenphp_worker_queue_depth{worker="[worker_name]"}`: Số lượng request đang chờ trong hàng đợi của worker.
- `frankenphp_opcache_restarts{reason="[reason]"}`: (thử nghiệm) Số lần lên lịch khởi động lại bộ nhớ dùng chung của OPcache, phân loại theo lý do (`oom`, `hash`, `manual`). Hỗ trợ PHP 8.4 trở lên.

Với các metrics của worker, phần giữ chỗ `[worker_name]` sẽ được thay bằng tên worker khai báo trong `Caddyfile`; nếu không có, đường dẫn tuyệt đối của tệp worker sẽ được sử dụng.

OPcache sẽ lên lịch khởi động lại khi bộ nhớ đệm đã đầy và tỷ lệ bộ nhớ lãng phí do hủy hiệu lực (invalidation) vượt quá `opcache.max_wasted_percentage`. Quá trình khởi động lại diễn ra ở thời điểm bắt đầu request tiếp theo; bộ nhớ đệm bị tắt cho đến lúc đó, và các PHP thread đang chạy vẫn có thể tham chiếu tới vùng nhớ cũ, dễ gây sập tiến trình. Bộ đếm này nên luôn ở mức 0: hãy tăng `opcache.memory_consumption`, `opcache.max_accelerated_files` hoặc `opcache.max_wasted_percentage`. Lý do `manual` sẽ không bao giờ xuất hiện vì FrankenPHP đã ghi đè `opcache_reset()`. Mỗi lần khởi động lại cũng được ghi vào log. Metric này sẽ bị loại bỏ khi OPcache hỗ trợ khởi động lại an toàn dưới ZTS.

## Endpoint trạng thái thread

FrankenPHP cung cấp endpoint `/frankenphp/threads` thông qua [Caddy admin API](https://caddyserver.com/docs/api).
Endpoint này trả về một bản chụp (snapshot) JSON trạng thái của toàn bộ các PHP thread đang hoạt động, rất hữu ích cho việc gỡ lỗi và xây dựng công cụ quan sát.

```console
curl -s http://localhost:2019/frankenphp/threads | jq .
```

### Định dạng phản hồi

Endpoint trả về một đối tượng JSON có cấu trúc như sau:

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

### Các trường dữ liệu

| Trường | Kiểu | Mô tả |
|---|---|---|
| `ReservedThreadCount` | integer | Số lượng thread được giữ chỗ cho tính năng tự động mở rộng nhưng chưa kích hoạt. |

Mỗi phần tử trong `ThreadDebugStates` bao gồm:

| Trường | Kiểu | Mô tả |
|---|---|---|
| `Index` | integer | Chỉ số của thread. |
| `Name` | string | Tên của thread (ví dụ: đường dẫn tệp worker). |
| `State` | string | Trạng thái nội bộ của thread (ví dụ: `ready`, `shutting down`). |
| `IsWaiting` | boolean | Cho biết thread có đang chờ nhận request hay không. |
| `IsBusy` | boolean | Cho biết thread có đang xử lý request hay không. |
| `WaitingSinceMilliseconds` | integer | Thời gian thread ở trạng thái nhàn rỗi, tính bằng mili giây. Bằng `0` nếu thread đang bận. |
| `CurrentURI` | string | URI hiện đang được xử lý. Rỗng nếu thread đang nhàn rỗi. |
| `CurrentMethod` | string | Phương thức HTTP của request hiện tại (ví dụ: `GET`, `POST`). Rỗng nếu thread đang nhàn rỗi. |
| `RequestStartedAt` | integer | Dấu thời gian Unix (tính bằng mili giây) lúc request hiện tại bắt đầu. Bằng `0` nếu thread đang nhàn rỗi. |
| `RequestCount` | integer | Tổng số request mà thread này đã xử lý từ khi khởi động. |
| `MemoryUsage` | integer | Lượng bộ nhớ PHP hiện tại mà thread đang sử dụng, tính bằng byte. |
