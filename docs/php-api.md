---
title: FrankenPHP PHP API reference
description: Every PHP function, constant, variable, and exception class provided by FrankenPHP, with signatures, return values, errors, and links to the related guides.
---

# PHP API reference

This page lists the functions, constants, variables, and classes that FrankenPHP adds to PHP.

| Function                                                        | Purpose                                                         |
| --------------------------------------------------------------- | --------------------------------------------------------------- |
| [`frankenphp_handle_request()`](#frankenphp_handle_request)     | Handle a request in a worker script                             |
| [`frankenphp_finish_request()`](#frankenphp_finish_request)     | Send the response and continue running the script               |
| [`headers_send()`](#headers_send)                               | Send the headers immediately, including informational responses |
| [`frankenphp_request_headers()`](#frankenphp_request_headers)   | Get the headers of the request                                  |
| [`frankenphp_response_headers()`](#frankenphp_response_headers) | Get the headers of the response                                 |
| [`mercure_publish()`](#mercure_publish)                         | Publish an update to the built-in Mercure hub                   |
| [`frankenphp_log()`](#frankenphp_log)                           | Write a structured log                                          |

In scripts run with `frankenphp php-cli`, `frankenphp_log()` is the only one of these functions that is available.

## Functions

### `frankenphp_handle_request()`

```php
function frankenphp_handle_request(callable $callback): bool
```

Waits for a request, then calls `$callback` to handle it.
The superglobals are updated before the callback is called.

It returns:

- `true` when a request has been handled: call the function again to wait for the next one
- `false` when the worker script must stop, because FrankenPHP is shutting down or restarting the workers: leave the loop and let the script end

If the callback throws an exception that it doesn't catch, the exception is reported like any uncaught exception, the request ends, and the function still returns `true`.
Calling `exit()` in the callback stops the worker script, and FrankenPHP starts it again.

Throws a `RuntimeException` when called outside a worker script.

See [Worker mode](worker.md#writing-a-custom-frankenphp-worker-script) for a complete example.

### `frankenphp_finish_request()`

```php
function frankenphp_finish_request(): bool
```

Sends the response to the client and continues running the script.
Use it to run slow tasks, such as sending an email, without making the client wait:

```php
<?php

echo 'Thank you!';

frankenphp_finish_request();

// The client already has the response: this output is discarded
echo 'Too late';
```

Returns `true`, or `false` if the request was already finished.

The thread stays busy until the script ends.

Alias: `fastcgi_finish_request()`, for compatibility with PHP-FPM.

### `headers_send()`

```php
function headers_send(int $status = 200): int
```

Sends the headers immediately, with the given status code.

With an informational status code (from `100` to `199`), it can be called several times, and the final response can still be sent afterward.
The headers already set are also part of the final response, unless they are removed with `header_remove()`.

See [Early Hints](early-hints.md) for an example.

### `frankenphp_request_headers()`

```php
function frankenphp_request_headers(): array
```

Returns the headers of the current request, as an associative array.

Aliases: `apache_request_headers()` and `getallheaders()`.

### `frankenphp_response_headers()`

```php
function frankenphp_response_headers(): array|bool
```

Returns the headers set for the response so far, as an associative array.
If a header has been added several times, only its last value is returned. Use [`headers_list()`](https://www.php.net/manual/function.headers-list.php) to get all of them.

Alias: `apache_response_headers()`.

### `mercure_publish()`

```php
function mercure_publish(string|array $topics, string $data = '', bool $private = false, ?string $id = null, ?string $type = null, ?int $retry = null): string
```

Publishes an update to the built-in Mercure hub, and returns the ID of the update.

- **`topics`**: The topic of the update, or a list of topics. The first one is the canonical topic, the others are alternate topics.
- **`data`**: The content of the update.
- **`private`**: Whether to send the update only to the subscribers authorized to receive it.
- **`id`**: The ID of the update. The hub generates one by default.
- **`type`**: The type of the event, used by `EventSource` in the browser.
- **`retry`**: The reconnection time of the client, in milliseconds.

Throws a `RuntimeException` if no hub is configured, if FrankenPHP was built without Mercure support, or if publishing fails.
Throws a `TypeError` or a `ValueError` if an argument is invalid.

See [Real-time](mercure.md) to enable the hub.

### `frankenphp_log()`

```php
function frankenphp_log(string $message, int $level = FRANKENPHP_LOG_LEVEL_INFO, array $context = []): void
```

Writes a structured log, with an optional severity level and context.

See [Logging](logging.md#frankenphp_log) for the parameters and an example.

## Constants

The severity levels accepted by `frankenphp_log()`:

| Constant                     | Value |
| ---------------------------- | ----- |
| `FRANKENPHP_LOG_LEVEL_DEBUG` | `-4`  |
| `FRANKENPHP_LOG_LEVEL_INFO`  | `0`   |
| `FRANKENPHP_LOG_LEVEL_WARN`  | `4`   |
| `FRANKENPHP_LOG_LEVEL_ERROR` | `8`   |

When a script handles a request, the `PHP_SAPI` constant is `frankenphp`.

## Variables

In a worker script, `$_SERVER['FRANKENPHP_WORKER']` is set to `1`.
Use it to write a script that works both with and without worker mode:

```php
<?php

$handler = static function (): void {
    echo 'Hello!';
};

if (isset($_SERVER['FRANKENPHP_WORKER'])) {
    while (frankenphp_handle_request($handler)) {
        gc_collect_cycles();
    }
} else {
    $handler();
}
```

## Exceptions

These exceptions are thrown when a script reads a request body that FrankenPHP can't return entirely, through `php://input` or `request_parse_body()`:

| Class                                       | Thrown when                                                      |
| ------------------------------------------- | ---------------------------------------------------------------- |
| `FrankenPHP\RequestBodyException`           | Never thrown directly: catch it to handle both cases below       |
| `FrankenPHP\RequestBodyTooLargeException`   | The body is larger than the configured limit                     |
| `FrankenPHP\RequestBodyIncompleteException` | The body ended before its announced length, or reading timed out |

See [Request body size limit](config.md#request-body-size-limit) and [Incomplete request bodies](config.md#incomplete-request-bodies) for details.
