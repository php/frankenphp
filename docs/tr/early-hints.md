---
title: FrankenPHP ile PHP'den HTTP 103 Early Hints gönderme
description: FrankenPHP, HTTP 103 Early Hints durum kodunu yerel olarak destekler; böylece PHP uygulamaları nihai yanıt hazır olmadan varlıkların önceden yüklenmesini sağlayabilir.
---

# Early Hints

FrankenPHP [103 Early Hints durum kodunu](https://developer.chrome.com/blog/early-hints/) yerel olarak destekler.
Early Hints kullanmak web sayfalarınızın yüklenme süresini %30 oranında iyileştirebilir.

```php
<?php

header('Link: </style.css>; rel=preload; as=style');
headers_send(103);

// yavaş algoritmalarınız ve SQL sorgularınız 🤪

echo <<<'HTML'
<!DOCTYPE html>
<title>Hello FrankenPHP</title>
<link rel="stylesheet" href="style.css">
HTML;
```

Early Hints hem normal hem de [worker](worker.md) modları tarafından desteklenir.
