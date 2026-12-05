---
title: Build Docker image FrankenPHP với GitHub Actions
description: Sử dụng GitHub Actions để tự động build và đẩy Docker image FrankenPHP lên registry khi có pull request, merge vào main và tạo thẻ phát hành.
---

# Sử dụng GitHub Actions

Repository này tự động build và triển khai Docker image lên [Docker Hub](https://hub.docker.com/r/dunglas/frankenphp) trên
mỗi pull request được duyệt, hoặc trên chính fork của bạn sau khi thiết lập.

## Thiết lập GitHub Actions

Trong phần cài đặt của repository, tại mục secrets, hãy thêm các secret sau:

- `REGISTRY_LOGIN_SERVER`: Docker registry cần dùng (ví dụ `docker.io`).
- `REGISTRY_USERNAME`: Tên người dùng để đăng nhập vào registry (ví dụ `dunglas`).
- `REGISTRY_PASSWORD`: Mật khẩu để đăng nhập vào registry (ví dụ một access key).
- `IMAGE_NAME`: Tên của image (ví dụ `dunglas/frankenphp`).

## Build và đẩy image

1. Tạo một Pull Request hoặc push lên fork của bạn.
2. GitHub Actions sẽ build image và chạy toàn bộ kiểm thử.
3. Nếu quá trình build thành công, image sẽ được đẩy lên registry với tag `pr-x`, trong đó `x` là số thứ tự của PR.

## Triển khai image

1. Sau khi Pull Request được merge, GitHub Actions sẽ tiếp tục chạy kiểm thử và build một image mới.
2. Nếu quá trình build thành công, tag `main` sẽ được cập nhật trên Docker registry.

## Phát hành (Releases)

1. Tạo một tag mới trong repository.
2. GitHub Actions sẽ build image và chạy toàn bộ kiểm thử.
3. Nếu quá trình build thành công, image sẽ được đẩy lên registry với tag trùng với tên tag Git (ví dụ `v1.2.3` và `v1.2` sẽ được tạo).
4. Tag `latest` cũng sẽ được cập nhật.
