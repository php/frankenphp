---
title: Khả năng quan sát (Observability) của FrankenPHP với metrics, log và Ember TUI
description: Giám sát FrankenPHP trong môi trường phát triển và production bằng Prometheus metrics, log có cấu trúc, bảng điều khiển Ember TUI và cấu hình thu thập Grafana tùy chỉnh.
---

# Khả năng quan sát (Observability)

FrankenPHP tích hợp sẵn các tính năng quan sát hệ thống: [metrics tương thích Prometheus](metrics.md) và [ghi log có cấu trúc](logging.md).
Khi kết hợp cùng các công cụ khuyến nghị bên dưới, bạn sẽ nắm rõ toàn bộ hành vi của ứng dụng PHP trong cả môi trường phát triển lẫn production.

## Ember TUI và Prometheus exporter

[Ember](https://github.com/alexandre-daubois/ember) là cách thân thiện nhất để giám sát FrankenPHP.

Công cụ này kết nối tới admin API của Caddy và tích hợp sâu với FrankenPHP, mang lại khả năng giám sát thời gian thực mà không cần cấu hình hay hạ tầng bên ngoài.

Ember được thiết kế cho cả môi trường phát triển và production, với bảng điều khiển TUI khi phát triển cục bộ và chế độ daemon xuất metrics Prometheus cho giám sát production.

> [!TIP]
> Xem [tài liệu Ember](https://github.com/alexandre-daubois/ember) để biết danh sách đầy đủ tính năng và hướng dẫn thiết lập chi tiết.

## Metrics

FrankenPHP xuất các metrics tương thích Prometheus cho thread, worker, tiến trình xử lý request và độ sâu hàng đợi khi [metrics của Caddy](https://caddyserver.com/docs/metrics) được bật.

Xem trang [Metrics](metrics.md) để biết danh sách đầy đủ các metrics khả dụng.

## Ghi log

FrankenPHP tích hợp với hệ thống ghi log của Caddy và cung cấp hàm `frankenphp_log()` để ghi log có cấu trúc kèm mức độ nghiêm trọng và dữ liệu ngữ cảnh, giúp việc thu thập vào các nền tảng như Datadog, Grafana Loki hay Elastic trở nên dễ dàng.

Xem trang [Ghi log](logging.md) để biết chi tiết cách sử dụng.

## Cấu hình Prometheus/Grafana tùy chỉnh

Nếu bạn muốn sử dụng hệ thống giám sát tùy chỉnh, bạn có thể thu thập (scrape) metrics của FrankenPHP trực tiếp.
Có hai lựa chọn:

1. **Scrape trực tiếp từ Caddy**: Caddy xuất metrics tại admin endpoint (mặc định: `localhost:2019/metrics`).
2. **Scrape qua Ember**: khi chạy Ember với cờ `--expose`, công cụ sẽ xuất các metrics của FrankenPHP cùng các chỉ số tính toán từ dữ liệu Caddy (RPS, phân vị độ trễ, tỷ lệ lỗi) trên một endpoint riêng biệt.
