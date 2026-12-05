---
title: Chạy Yii3 với FrankenPHP (Docker, chế độ worker)
description: Hướng dẫn chạy ứng dụng Yii3 với FrankenPHP bằng Docker image, cài đặt cục bộ hoặc chế độ worker cùng gói yii-runner-frankenphp.
---

# Yii3

## Chạy Yii3 với Docker image FrankenPHP

Phục vụ ứng dụng web [Yii](https://www.yiiframework.com/) bằng FrankenPHP rất đơn giản: bạn chỉ cần gắn (mount) thư mục dự án vào `/app` trong Docker image chính thức.

Chạy lệnh sau từ thư mục gốc của ứng dụng Yii:

```console
docker run -p 80:80 -p 443:443 -p 443:443/udp -v $PWD:/app dunglas/frankenphp
```

Và tận hưởng!

## Cài đặt Yii3 với FrankenPHP cục bộ

Ngoài ra, bạn có thể chạy các dự án Yii với FrankenPHP trực tiếp trên máy cục bộ:

1. [Tải tệp nhị phân tương ứng với hệ điều hành của bạn](README.md#tệp-nhị-phân-độc-lập)
2. Thêm cấu hình sau vào một tệp tên là `Caddyfile` trong thư mục gốc dự án Yii:

   ```caddyfile
   {
   	frankenphp
   }

   # Tên miền máy chủ của bạn
   localhost {
   	# Bật nén (tùy chọn)
   	encode zstd br gzip
   	# Thực thi các tệp PHP từ thư mục public/ và phục vụ tệp tĩnh
   	php_server {
   		root public/
   		try_files {path} index.php
   	}
   }
   ```

3. Khởi chạy FrankenPHP từ thư mục gốc dự án Yii: `frankenphp run`

## Chế độ worker cho Yii3

Để chạy ứng dụng Yii ở [chế độ worker](worker.md), hãy cài đặt [Yii FrankenPHP runner](https://github.com/yiisoft/yii-runner-frankenphp):

```console
composer require yiisoft/yii-runner-frankenphp
```

Sau đó tạo tệp `worker.php` trong thư mục gốc của ứng dụng:

```php
<?php

declare(strict_types=1);

use Yiisoft\Yii\Runner\FrankenPHP\FrankenPHPApplicationRunner;

require_once __DIR__ . '/vendor/autoload.php';

(new FrankenPHPApplicationRunner(rootPath: __DIR__))->run();
```

Cập nhật `Caddyfile` để khởi chạy ứng dụng ở chế độ worker:

```caddyfile
{
	frankenphp
}

localhost {
	encode zstd br gzip
	php_server {
		root public/
		worker ./worker.php {
			# Gửi toàn bộ request tới worker
			match *
			# Tải lại worker khi tệp PHP thay đổi (chỉ dùng khi phát triển)
			watch ./**/*.php
		}
	}
}
```

Nếu ứng dụng của bạn được tạo từ [mẫu ứng dụng Yii chính thức](https://github.com/yiisoft/app), hãy xem [Readme của gói](https://github.com/yiisoft/yii-runner-frankenphp) để tham khảo ví dụ `worker.php` đầy đủ với cấu hình debug, môi trường và xử lý lỗi.

Để giới hạn số request tối đa mà một worker xử lý trước khi khởi động lại (hữu ích để hạn chế rò rỉ bộ nhớ), hãy đặt biến môi trường `MAX_REQUESTS`. Mặc định, worker xử lý request không giới hạn.

Khi dùng chế độ worker, hãy đảm bảo các service lưu trạng thái (stateful) được đặt lại sau mỗi request. Xem [tài liệu chế độ worker](worker.md) và [tài liệu `StateResetter` của Yii DI](https://github.com/yiisoft/di#resetting-services-state) để biết thêm chi tiết.
