---
title: Enviando HTTP 103 Early Hints a partir do PHP com FrankenPHP
description: O FrankenPHP suporta nativamente o código de status HTTP 103 Early Hints, permitindo que aplicações PHP pré-carreguem assets antes que a resposta final esteja pronta.
---

# Early Hints

O FrankenPHP suporta nativamente o
[código de status 103 Early Hints](https://developer.chrome.com/blog/early-hints/).
Usar Early Hints pode melhorar o tempo de carregamento das suas páginas web em
30%.

```php
<?php

header('Link: </style.css>; rel=preload; as=style');
headers_send(103);

// seus algoritmos e consultas SQL lentos 🤪

echo <<<'HTML'
<!DOCTYPE html>
<title>Hello FrankenPHP</title>
<link rel="stylesheet" href="style.css">
HTML;
```

As Early Hints são suportadas tanto pelo modo normal quanto pelo modo
[worker](worker.md).
