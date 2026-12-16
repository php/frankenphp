---
title: Gửi HTTP 103 Early Hints từ PHP với FrankenPHP
description: FrankenPHP hỗ trợ gốc mã trạng thái HTTP 103 Early Hints, giúp ứng dụng PHP tải trước tài nguyên trước khi response cuối cùng sẵn sàng.
---

# Early Hints

FrankenPHP hỗ trợ gốc [mã trạng thái 103 Early Hints](https://developer.chrome.com/blog/early-hints/).
Sử dụng Early Hints có thể cải thiện thời gian tải trang web của bạn lên tới 30%.

```php
<?php

header('Link: </style.css>; rel=preload; as=style');
headers_send(103);

// các thuật toán nặng và truy vấn SQL chạy chậm của bạn 🤪

echo <<<'HTML'
<!DOCTYPE html>
<title>Hello FrankenPHP</title>
<link rel="stylesheet" href="style.css">
HTML;
```

Early Hints được hỗ trợ ở cả chế độ thông thường lẫn [chế độ worker](worker.md).
