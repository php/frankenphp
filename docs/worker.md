---
title: FrankenPHP worker mode: keep your PHP app in memory
description: Run FrankenPHP in worker mode to keep your PHP application bootstrapped between requests, cut bootstrap overhead, and serve responses in milliseconds.
---

# Using FrankenPHP workers

Boot your application once and keep it in memory.
FrankenPHP will handle incoming requests in a few milliseconds.

## Starting FrankenPHP worker scripts

### Running a FrankenPHP worker with Docker

Set the value of the `FRANKENPHP_CONFIG` environment variable to `worker /path/to/your/worker/script.php`:

```bash
docker run \
    -e FRANKENPHP_CONFIG="worker /app/path/to/your/worker/script.php" \
    -v $PWD:/app \
    -p 80:80 -p 443:443 -p 443:443/udp \
    dunglas/frankenphp
```

### Running a FrankenPHP worker with the standalone binary

Use the `--worker` option of the `php-server` command to serve the content of the current directory using a worker:

```bash
frankenphp php-server --worker /path/to/your/worker/script.php
```

If your PHP app is [embedded in the binary](embed.md), you can add a custom `Caddyfile` in the root directory of the app.
It will be used automatically.

It's also possible to [restart the worker on file changes](config.md#watching-for-file-changes) with the `--watch` option.
The following command will trigger a restart if any file ending in `.php` in the `/path/to/your/app/` directory or subdirectories is modified:

```bash
frankenphp php-server --worker /path/to/your/worker/script.php --watch="/path/to/your/app/**/*.php"
```

This feature is often used in combination with [hot reloading](hot-reload.md).

## Worker mode for Symfony

See [the FrankenPHP Symfony worker mode documentation](symfony.md#symfony-worker-mode-with-frankenphp).

## Worker mode for Laravel Octane

See [the FrankenPHP Laravel Octane documentation](laravel.md#laravel-octane).

## Writing a custom FrankenPHP worker script

The following example shows how to create your own worker script without relying on a third-party library:

```php
<?php
// public/index.php

// Boot your app
require __DIR__.'/vendor/autoload.php';

$myApp = new \App\Kernel();
$myApp->boot();

// Handler outside the loop for better performance (doing less work)
$handler = static function () use ($myApp) {
    try {
        // Called when a request is received,
        // superglobals, php://input and the like are reset
        echo $myApp->handle($_GET, $_POST, $_COOKIE, $_FILES, $_SERVER);
    } catch (\Throwable $exception) {
        // `set_exception_handler` is called only when the worker script ends,
        // which may not be what you expect, so catch and handle exceptions here
        (new \MyCustomExceptionHandler)->handleException($exception);
    }
};

$maxRequests = (int)($_SERVER['MAX_REQUESTS'] ?? 0);
for ($nbRequests = 0; !$maxRequests || $nbRequests < $maxRequests; ++$nbRequests) {
    $keepRunning = \frankenphp_handle_request($handler);

    // Do something after sending the HTTP response
    $myApp->terminate();

    // Call the garbage collector to reduce the chances of it being triggered in the middle of a page generation
    gc_collect_cycles();

    if (!$keepRunning) break;
}

// Cleanup
$myApp->shutdown();
```

Then, start your app and use the `FRANKENPHP_CONFIG` environment variable to configure your worker:

```bash
docker run \
    -e FRANKENPHP_CONFIG="worker ./public/index.php" \
    -v $PWD:/app \
    -p 80:80 -p 443:443 -p 443:443/udp \
    dunglas/frankenphp
```

By default, 2 workers per CPU are started.
You can also configure the number of workers to start:

```bash
docker run \
    -e FRANKENPHP_CONFIG="worker ./public/index.php 42" \
    -v $PWD:/app \
    -p 80:80 -p 443:443 -p 443:443/udp \
    dunglas/frankenphp
```

### Using PSR-15

If your app speaks [PSR-15](https://www.php-fig.org/psr/psr-15/) instead of superglobals, convert the request/response at the edges of the handler with [`nyholm/psr7`](https://github.com/Nyholm/psr7) and [`nyholm/psr7-server`](https://github.com/Nyholm/psr7-server):

```console
composer require nyholm/psr7 nyholm/psr7-server psr/http-server-handler
```

```php
<?php
// public/index.php

require __DIR__.'/vendor/autoload.php';

use Nyholm\Psr7\Factory\Psr17Factory;
use Nyholm\Psr7Server\ServerRequestCreator;

$myApp = new \App\Kernel(); // implements Psr\Http\Server\RequestHandlerInterface
$myApp->boot();

$psr17Factory = new Psr17Factory();
$creator = new ServerRequestCreator(
    $psr17Factory, // ServerRequestFactory
    $psr17Factory, // UriFactory
    $psr17Factory, // UploadedFileFactory
    $psr17Factory, // StreamFactory
);

$handler = static function () use ($myApp, $creator) {
    $response = $myApp->handle($creator->fromGlobals());

    http_response_code($response->getStatusCode());
    foreach ($response->getHeaders() as $name => $values) {
        foreach ($values as $value) {
            header("$name: $value", false);
        }
    }
    echo $response->getBody();
};

$maxRequests = (int)($_SERVER['MAX_REQUESTS'] ?? 0);
for ($nbRequests = 0; !$maxRequests || $nbRequests < $maxRequests; ++$nbRequests) {
    $keepRunning = \frankenphp_handle_request($handler);
    gc_collect_cycles();
    if (!$keepRunning) break;
}
```

### Restart the worker after a certain number of requests

As PHP was not originally designed for long-running processes, many libraries and legacy code still leak memory.
A workaround to using this type of code in worker mode is to restart the worker script after processing a certain number of requests:

The previous worker snippet allows configuring a maximum number of requests to handle by setting an environment variable named `MAX_REQUESTS`.

### Restart workers manually

While it's possible to restart workers [on file changes](config.md#watching-for-file-changes), it's also possible to restart all workers
gracefully via the [Caddy admin API](https://caddyserver.com/docs/api). If the admin is enabled in your
[Caddyfile](config.md#caddyfile-config), you can ping the restart endpoint with a simple POST request like this:

```bash
curl -X POST http://localhost:2019/frankenphp/workers/restart
```

### Worker failures

If a worker script crashes with a non-zero exit code, FrankenPHP will restart it with an exponential backoff strategy.
If the worker script stays up longer than the last backoff × 2,
it will not penalize the worker script and restart it again.
However, if the worker script continues to fail with a non-zero exit code in a short period of time
(for example, having a typo in a script), FrankenPHP will crash with the error: `too many consecutive failures`.

The number of consecutive failures can be configured in your [Caddyfile](config.md#caddyfile-config) with the `max_consecutive_failures` option:

```caddyfile
frankenphp {
    worker {
        # ...
        max_consecutive_failures 10
    }
}
```

### Number of threads

Worker threads come on top of `num_threads`, which counts the threads left for the requests no worker serves, and `max_threads` limits the whole process, workers included.

When it is not set, `num_threads` defaults to what is left of 2x the number of available CPUs once the workers have their threads, one at the very least: a worker with the default `num` leaves one thread for the other requests.

## Background workers

This feature is experimental.

A background worker runs its script in a loop outside the HTTP request cycle, on its own PHP thread. It is declared like any worker, with the `background` option; `num` defaults to one thread, and a `name` left out is generated from the script path as for HTTP workers:

```caddyfile
php_server {
	worker {
		file jobs.php
		num 1
		name jobs
		background
	}
}
```

The script takes a handle on the worker, `new FrankenPHP\WorkerHandle()`, and calls `tick()` on it once it is set up. The first call marks the worker ready: the server start waits for that point, and an exit before it counts as a failure. Until that call, `max_execution_time` applies as in any request, 30 seconds by default: a setup that outlives it is ended and counts as a boot failure, so raise the limit in `php_ini`, or call `set_time_limit()` in the script, when the setup legitimately takes longer. This bound only holds on PHP builds with Zend max execution timers (`--enable-zend-max-execution-timers`, see [the compilation guide](compile.md)): elsewhere FrankenPHP disables `max_execution_time`, and the `boot_timeout` of the worker ends the wait instead: 30 seconds by default, matching PHP's own `max_execution_time`, after which the start fails with the name of the worker that never ticked. Its script is then stopped, at once if it waits on its handle, or by the force-kill a second later otherwise. Set `boot_timeout` to `0` to wait forever, with a warning logged after 10 seconds; it applies on every build when set. From the first call on, the run has no time limit, like the CLI. Every call returns `false` once FrankenPHP drains the worker, on shutdown, reboot or restart, and `true` otherwise. It never hands out work: like `frankenphp_handle_request()`, it is where the runtime and the script meet.

A script with nothing else to wait on waits in `tick()` itself, by giving it a timeout in seconds: the call returns once FrankenPHP needs the script, or after that long, and `null` waits without a limit. A worker doing something every minute is a loop on it, which a drain leaves at once:

```php
<?php

$handle = new FrankenPHP\WorkerHandle();

do {
    refreshSomething();
} while ($handle->tick(60.0));

// drained: return, FrankenPHP re-runs or stops the script
```

Without a timeout, `tick()` never waits: a script with more to wait on waits on the handle, which is an `Io\Poll\Handle`, and ticks between two waits. An `Io\Poll\Context` takes the handle as it is, next to whatever else the script waits on.

```php
<?php

use Io\Poll\{Context, Event};

$handle = new FrankenPHP\WorkerHandle();

$poll = new Context();
$poll->add($handle, [Event::Read]);
// plus the handles the script waits on

while ($handle->tick()) {
    foreach ($poll->wait() as $watcher) {
        // the worker's handle triggered, or one of the script's
    }

    doSomeWork();
}

// drained: return, FrankenPHP re-runs or stops the script
```

The handle becomes readable when FrankenPHP needs the script's attention, its drain included, and `tick()` consumes whatever was written there. What it carries is not part of the contract. It is readable once right after the script starts, so a loop that waits on it ticks by itself and the worker is ready as soon as its loop runs.

`Io\Poll` comes with PHP 8.6 and polls with `epoll` or `kqueue`. On 8.2 to 8.5 the handle implements the same interface, so the loop above runs unchanged with [symfony/polyfill-io-poll](https://github.com/symfony/polyfill/tree/1.x/src/Io/Poll), which backs the context with `stream_select()`.

An event loop takes the handle through its stream, `getStream()`. With [Revolt](https://revolt.run), the loop of amphp:

```php
<?php

use Revolt\EventLoop;

$handle = new FrankenPHP\WorkerHandle();
EventLoop::onReadable($handle->getStream(), function () use ($handle): void {
    if (!$handle->tick()) {
        // drained: stop the loop, the script returns and FrankenPHP moves on
        EventLoop::getDriver()->stop();
    }
});

// the script's own watchers go here

EventLoop::run();
```

The wake-up sent at start makes the callback run as soon as the loop does, which is when the worker becomes ready.

That stream is there for the libraries that take one, and waiting is all it supports: reading it steals the bytes `tick()` would have consumed, and throws before the first `tick()` when it would block, since the start would wait on it for good; writing to it lands in a buffer FrankenPHP never drains, so a script that fills it blocks itself, and closing it is safe since the next `getStream()` on the same handle opens a fresh one over the same socket. A script can also wait on it directly, with a blocking read such as `fgets()` or with `stream_select()`, keeping in mind that `stream_select()` rejects a descriptor of `1024` or higher (`FD_SETSIZE`), which a worker re-run while the server holds more than a thousand connections will have. `tick()` itself uses `poll()` and is not affected.

Misuse, such as a handle outside of a background worker, throws a `LogicException`, and conditions of the moment throw a `RuntimeException`.

A background worker serves no request, but its script is a PHP file like any other: under the document root, a request for it runs it on a regular thread, where `new FrankenPHP\WorkerHandle()` throws, so keep it outside of the root, with a path such as `../workers/jobs.php` since worker paths are resolved against it.

`$_SERVER['FRANKENPHP_WORKER_BACKGROUND']` is set to `1`, and `FRANKENPHP_WORKER`, the variable of HTTP workers, is not, so a script serving both roles tests which of the two is set. Several workers may run the same script: `getName()` on the handle tells them apart, and the [threads endpoint](metrics.md#threads-state-endpoint) of the admin API names their threads after them. Background worker threads count like the threads of HTTP workers, on top of `num_threads` and within `max_threads`; they don't autoscale, so `max_threads` is not allowed on them. From Go, declare one with `WithWorkerBackground()`.

### Sharing state with background workers

A background worker publishes snapshots in vars namespaces, declared with `vars` on the worker, and requests and other workers read them with `frankenphp_get_vars()`, by namespace:

```caddyfile
php_server {
	worker {
		file config.php
		background
		vars redis feature_flags
	}
}
```

```php
// background worker
$handle = new FrankenPHP\WorkerHandle();
$handle->setVars('redis', ['dsn' => 'redis://cache:6379']);
$handle->setVars('feature_flags', ['beta' => true]);
// ...

// request, HTTP worker or another background worker
$flags = frankenphp_get_vars('feature_flags');
```

A namespace has one publisher in a `php_server`, and one among the global workers; a reader gets the one of its `php_server` first, then the global one. In a worker script, what runs between two requests reads as the request before it did, and what runs before the first one as the worker does. One worker may publish as many namespaces as the application wants, so splitting them across workers is a matter of threads, failure caps and timeouts, not of addressing. A worker publishing vars runs a single thread, so each snapshot has one writer, and `getNamespaces()` on its handle returns what the configuration declared.

Values must be null, scalars, arrays or enums, and a snapshot can't be larger than `memory_limit`, as its copy lives outside of request memory. Each call replaces the whole snapshot of its namespace and readers get a copy, so the worker can publish at any time and a request always sees a consistent one. A thread keeps the copy it made until the snapshot changes: reading it again in the same request, or in the next requests of a worker script, hands the same array out without copying it again. Every declared namespace is published before the first tick of a run, which `tick()` enforces: since the server accepts requests once the background workers are ready, requests never wait for a snapshot, and while a worker restarts they keep getting its last ones.

`frankenphp_get_vars()` can only block while workers boot, a background worker or the bootstrap of an HTTP worker waiting for the publisher of a namespace. A cycle between background workers throws instead of hanging, and so does a wait once the start failed. A namespace no worker publishes throws a `RuntimeException`.

### Sending tasks to background workers

A background worker receives the task namespaces declared with `tasks` on it, and a request, an HTTP worker or another background worker hands work to it by constructing a `FrankenPHP\SentTaskHandle` with one of those namespaces, resolved the way `frankenphp_get_vars()` resolves vars: within the `php_server` first, then among global workers, and for what a worker script runs between two requests, as for the request before. A namespace no worker receives throws a `RuntimeException`.

```caddyfile
php_server {
	worker {
		file images.php
		background
		num 4
		tasks image.resize image.thumbnail
	}
}
```

A namespace has one receiving worker per scope, and the threads of that worker share one queue for all its namespaces, so a pool is sized for the work it takes on, and `getNamespace()` on a received task tells which namespace it was sent to. The payload follows the same rules as `setVars()`: null, scalars, arrays or enums. Constructing queues the task and returns, without waiting: the task stays queued for as long as its handle lives. A thread has `$pickupTimeout` seconds to pick the task up, 30 by default, counted from the construction: past it the task leaves the queue and `read()` throws. `read()` blocks for the next update and returns `null` once the worker completed the task. It takes no timeout: a wait that must end goes through a context or `stream_select()` first, which take one. `abandon()`, like dropping the handle, gives up on the task, which leaves the queue if no thread took it yet. Waiting on a task, alone or with others, goes through a context as it does for the worker's handle, or through `getStream()` for a library that takes a stream: reading that stream returns nothing, at once, it is not writable, and closing it leaves the task alone: the handle hands out a fresh one.

On the worker side, each task sent wakes one waiting thread of the worker: in `tick()` when it waits there, as in the example below, or through its handle, in the other loops of the previous section. A wake-up is not a count, and in a pool it may belong to a task a sibling thread took: `receive()` dequeues a task, a `FrankenPHP\ReceivedTaskHandle`, or returns `null` when there is none, without ever waiting, so the example drains the queue on each wake-up and treats `null` as the normal outcome. A thread that ticks while tasks are queued does not wait, whichever loop shape it uses: `tick()` returns at once, and so does a wait on the handle. Before it sleeps, a thread waiting in `tick()`, or in `read()` for an answer, first watches for what it waits for, about as long as its own wake-ups take: what comes meanwhile costs no system call, and a thread whose waits keep outlasting the watch goes straight to sleep. A busy worker shows it as CPU time, an idle one does not. `update()` sends progress back, `complete()` ends the task with a last update when one is given, and a task let go of without `complete()`, by `abort()`, by dropping its handle or ending the script, a `complete()` from a destructor or a shutdown function at that point included, makes the sender's next `read()` throw. When the sender gives up instead, the task's side of the worker becomes readable and its stream reaches EOF, so a context or a `feof()` tells a long task that nobody waits for its result, and `update()` returns `false`.

```php
// background worker
$handle = new FrankenPHP\WorkerHandle();
while ($handle->tick(null)) {
    while ($task = $handle->receive()) {
        $task->update(['progress' => 50]);
        $task->complete(['result' => process($task->getNamespace(), $task->getPayload())]);
    }
}

// request, HTTP worker or another background worker
$task = new FrankenPHP\SentTaskHandle('image.resize', ['file' => 'photo.jpg']);
while (null !== $update = $task->read()) {
    // ['progress' => 50], then ['result' => ...]
}
```

Both task handles are `Io\Poll\Handle` as well, so a context follows several tasks at once, and a script that never asks for a stream has none built for it:

```php
use Io\Poll\{Context, Event};

$poll = new Context();
$tasks = [];
foreach (['photo.jpg', 'logo.png'] as $file) {
    $tasks[$file] = new FrankenPHP\SentTaskHandle('image.resize', ['file' => $file]);
    $poll->add($tasks[$file], [Event::Read], $file);
}

while ($tasks) {
    foreach ($poll->wait() as $watcher) {
        $file = $watcher->getData();
        if (null === $update = $tasks[$file]->read()) {
            // complete: stop watching it
            $watcher->remove();
            unset($tasks[$file]);
        }
    }
}
```

A task stays readable while it has something to read, so watch it level-triggered, the default: with `Event::EdgeTriggered`, what comes while an update is unread is not reported.

`getStream()` is there for the libraries that take a stream, and `stream_select()` works on it as it does on the worker's handle, `FD_SETSIZE` limit included: `read()` and `Io\Poll` have none. Unlike the worker's handle, a read on it never waits.

Nothing in this API waits but `tick()` when it is given a timeout, `read()`, and the contexts or streams a script waits on, so both sides fit in an event loop, and neither can hold the other. `update()` and `complete()` return at once: the updates a sender has not read yet are kept for it, and `update()` returns `false` once the sender gave up. The price is that FrankenPHP does not push back: a sender that queues tasks faster than the worker takes them, or a worker that streams to a sender that does not read, grows the memory of the server, outside of `memory_limit`. The `frankenphp_worker_queue_depth` [metric](metrics.md) shows the former. The channel of a task is a pair of eventfd descriptors on Linux and a socket pair elsewhere, made when a script first waits on the task that way and closed with it.

## Superglobals behavior

[PHP superglobals](https://www.php.net/manual/language.variables.superglobals.php) (`$_SERVER`, `$_ENV`, `$_GET`...)
behave as follows:

- before the first call to `frankenphp_handle_request()`, superglobals contain values bound to the worker script itself
- during and after the call to `frankenphp_handle_request()`, superglobals contain values generated from the processed HTTP request, each call to `frankenphp_handle_request()` changes the superglobals values

To access the superglobals of the worker script inside the callback, you must copy them and import the copy in the scope of the callback:

```php
<?php
// Copy worker's $_SERVER superglobal before the first call to frankenphp_handle_request()
$workerServer = $_SERVER;

$handler = static function () use ($workerServer) {
    var_dump($_SERVER); // Request-bound $_SERVER
    var_dump($workerServer); // $_SERVER of the worker script
};

// ...
```

Most superglobals (`$_GET`, `$_POST`, `$_COOKIE`, `$_FILES`, `$_SERVER`, `$_REQUEST`) are automatically reset between requests.
However, **`$_ENV` is currently not reset between requests**.
This means that any modifications made to `$_ENV` during a request will persist and be visible to subsequent requests handled by the same worker thread.
Avoid storing request-specific or sensitive data in `$_ENV`.

## State persistence

Because worker mode keeps the PHP process alive between requests, FrankenPHP only resets the state tied to the HTTP request being handled: superglobals (except `$_ENV`), the request body, response headers and output, and the session.
Everything else is shared between the requests handled by the same thread, as in a long-running CLI script, including:

- **Static variables**: Variables declared with `static` inside functions or methods retain their values between requests.
- **Class static properties**: Static properties on classes persist between requests.
- **Global variables**: Variables in the global scope of the worker script persist between requests.
- **In-memory caches**: Any data stored in memory (arrays, objects) outside the request handler persists.
- **Runtime engine settings**: Changes made with `ini_set()`, `stream_context_set_default()`, `date_default_timezone_set()`, `chdir()`, `stream_wrapper_register()`, `set_error_handler()` or `set_exception_handler()` stay in effect for later requests. Never store request- or user-specific values there, such as credentials in the default stream context: pass an explicit context to each call instead.
- **Engine and extension state**: `error_get_last()`, `libxml_get_errors()` and `libxml_get_last_error()` return the errors an earlier request left behind. `http_get_last_response_headers()` returns the response headers of the last HTTP call made on the thread, even by an earlier request. `strtok()` continues the string an earlier request gave it. `mt_rand()`, `rand()`, `shuffle()`, `str_shuffle()` and `array_rand()` share one generator, seeded at its first use or by `mt_srand()` or `srand()` and not reseeded between requests: later requests continue its sequence. `lcg_value()` also uses a generator seeded once per thread, which PHP code can't reseed. The errors, headers and strings can contain another client's data, and the random values a client sees can let it predict those generated later for other clients on the same thread: reset them as shown below.
- **Objects in reference cycles**: The garbage collector destroys them when PHP triggers it, possibly while a later request is handled, so their destructors run in that request and their output goes to its client. Call `gc_collect_cycles()` after `frankenphp_handle_request()` returns, as in the example above.
- **Shutdown functions**: Callbacks registered with `register_shutdown_function()` run when the worker script stops, not at the end of the request that registered them, and stay in memory until then. If a request stops the script (`exit()`, a fatal error, a timeout), they run inside that request and their output and headers go to its client. Register them once, outside the handler, and run per-request work at the end of the handler or after `frankenphp_handle_request()` returns.
- **Process-wide settings**: `umask()` and `setlocale()` change the whole FrankenPHP process, not only the current thread. Worker mode doesn't restore them between requests, and in every mode they also affect requests running at the same time. Set them once at startup, or call `chmod()` on created files instead of changing the umask.

This is by design and is what makes worker mode fast. However, it requires attention to avoid unintended side effects:

```php
<?php
function getCounter(): int {
    static $count = 0;
    return ++$count; // Increments across requests!
}

$handler = static function () {
    echo getCounter(); // 1, 2, 3, ... for each request on this thread
};

while (\frankenphp_handle_request($handler)) {
    // ...
}
```

When writing worker scripts, make sure to reset any request-specific state between requests.
PHP provides functions to reset the engine and extension state listed above:

```php
<?php
$handler = static function () {
    // ...
};

while (\frankenphp_handle_request($handler)) {
    error_clear_last();
    libxml_clear_errors(); // requires the libxml extension
    http_clear_last_response_headers(); // PHP 8.4+
    mt_srand(); // reseeds randomly, as outside worker mode
}
```

Pass the string to tokenize in the first call to `strtok()` of each request, instead of relying on an earlier call.
Prefer a `Random\Randomizer` instance with its own engine over seeding the global generator.
Generate security-sensitive values, such as tokens and passwords, with `random_int()`, `random_bytes()` or `Random\Randomizer` (its default engine is cryptographically secure), never with `mt_rand()`, `rand()` or `lcg_value()`.

Frameworks like [Symfony](symfony.md) and [Laravel Octane](laravel.md) take care of resetting most state for you, but you may still need to reset your own services. With Symfony, services that hold request-specific state should implement [`Symfony\Contracts\Service\ResetInterface`](https://github.com/symfony/contracts/blob/main/Service/ResetInterface.php) so they're reset by the kernel between requests.
