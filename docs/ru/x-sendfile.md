---
title: Обслуживание больших файлов с помощью X-Sendfile и X-Accel-Redirect в FrankenPHP
description: Настройте FrankenPHP так, чтобы после выполнения PHP-кода отправка больших статических файлов делегировалась веб-серверу с помощью заголовков X-Sendfile или X-Accel-Redirect.
---

# Эффективное обслуживание больших статических файлов (`X-Sendfile`/`X-Accel-Redirect`)

Обычно статические файлы могут обслуживаться напрямую веб-сервером,
но иногда перед их отправкой необходимо выполнить некоторый PHP-код:
контроль доступа, статистика, пользовательские HTTP-заголовки...

К сожалению, использование PHP для обслуживания больших статических файлов неэффективно по сравнению
с прямым использованием веб-сервера (перегрузка памяти, снижение производительности...).

FrankenPHP позволяет делегировать отправку статических файлов веб-серверу
**после** выполнения пользовательского PHP-кода.

Для этого вашему PHP-приложению достаточно задать специальный HTTP-заголовок,
содержащий путь к файлу, который нужно отдать. FrankenPHP позаботится об остальном.

Эта функция известна как **`X-Sendfile`** в Apache и **`X-Accel-Redirect`** в NGINX.

В следующих примерах предполагается, что корневым каталогом документов проекта является директория `public/`
и что мы хотим использовать PHP для обслуживания файлов, хранящихся вне директории `public/`,
из директории с именем `private-files/`.

## Настройка X-Accel-Redirect в Caddyfile FrankenPHP

Сначала добавьте следующую конфигурацию в ваш `Caddyfile`, чтобы включить эту функцию:

```patch
	root public/
	# ...

+	# Необходимо для Symfony, Laravel и других проектов, использующих компонент Symfony HttpFoundation
+	request_header X-Sendfile-Type x-accel-redirect
+	request_header X-Accel-Mapping ../private-files=/private-files
+
+	intercept {
+		@accel header X-Accel-Redirect *
+		handle_response @accel {
+			root private-files/
+			rewrite * {resp.header.X-Accel-Redirect}
+			method * GET
+
+			# Удалить заголовок X-Accel-Redirect, заданный PHP, для повышения безопасности
+			header -X-Accel-Redirect
+
+			file_server
+		}
+	}

	php_server
```

## Чистый PHP

Задайте относительный путь к файлу (от `private-files/`) в качестве значения заголовка `X-Accel-Redirect`:

```php
header('X-Accel-Redirect: file.txt');
```

## Проекты, использующие компонент Symfony HttpFoundation (Symfony, Laravel, Drupal...)

Подробности об использовании этой функции с Symfony HttpFoundation см. в [документации по Symfony](symfony.md#обслуживание-больших-статических-файлов-x-sendfile).
