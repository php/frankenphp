---
title: FrankenPHP performance tuning guide
description: "Tune FrankenPHP for higher throughput and lower latency: thread count, worker mode, glibc vs musl, Go runtime, OPcache, JIT, and Caddyfile options."
---

# Performance

By default, FrankenPHP tries to offer a good compromise between performance and ease of use.
However, it is possible to substantially improve performance using an appropriate configuration.

## Tuning FrankenPHP threads and workers

By default, FrankenPHP starts 2 times more threads and workers (in worker mode) than the available number of CPU cores.

The appropriate values depend heavily on how your application is written, what it does, and your hardware.
We strongly recommend changing these values. For best system stability, it is recommended to have `max_threads` x `memory_limit` < `available_memory`, since `max_threads` bounds every thread the process runs.

To find the right values, it's best to run load tests simulating real traffic.
[k6](https://k6.io) and [Gatling](https://gatling.io) are good tools for this.

To configure the number of threads, use the `num_threads` option of the global `frankenphp` directive.

To change the number of workers, use the `num` option of the `worker` section of the `frankenphp` directive.

`num_threads` counts the threads serving the requests no worker serves, and the threads a worker starts come on top of it, so giving a worker more threads never takes capacity away from the rest of the site. `max_threads` limits the whole process, workers included, which is what the memory heuristic of `auto` bounds. The startup log reports what that adds up to, as `total_threads` and `worker_threads`.

### `max_threads`

While it's always better to know exactly what your traffic will look like, real-life applications tend to be more
unpredictable. The `max_threads` [configuration](config.md#caddyfile-config) allows FrankenPHP to automatically spawn additional threads at runtime up to the specified limit.
`max_threads` can help you figure out how many threads you need to handle your traffic and can make the server more resilient to latency spikes.
If set to `auto`, the limit will be estimated by dividing the memory available by the `memory_limit` in your `php.ini`.
The memory available is the system's, capped by the memory limit of the Go runtime: `frankenphp run` and `frankenphp php-server`
set it to 90% of the memory limit of the container, or of the system memory without one (`AUTOMEMLIMIT` changes this ratio),
and `GOMEMLIMIT` sets it explicitly. If not able to do so, for instance outside of Linux without `GOMEMLIMIT`,
`auto` will instead default to twice the threads started at boot. Keep in mind that `auto` might strongly underestimate the number of threads needed.
`max_threads` is similar to PHP-FPM's [pm.max_children](https://www.php.net/manual/install.fpm.configuration.php#pm.max-children). The main difference is that FrankenPHP uses threads instead of
processes and automatically delegates them across different worker scripts and 'classic mode' as needed.

## Worker mode for higher throughput

Enabling [the FrankenPHP worker mode](worker.md) dramatically improves performance,
but your app must be adapted to be compatible with this mode:
you need to create a worker script and to be sure that the app is not leaking memory.

## Avoid musl in production: prefer glibc builds

The Alpine Linux variant of the official Docker images and the default binaries we provide are using [the musl libc](https://musl.libc.org).

PHP is known to be [slower](https://gitlab.alpinelinux.org/alpine/aports/-/issues/14381) when using this alternative C library instead of the traditional GNU library,
especially when compiled in ZTS mode (thread-safe), which is required for FrankenPHP. The difference can be significant in a heavily threaded environment.

Also, [some bugs only happen when using musl](https://github.com/php/php-src/issues?q=sort%3Aupdated-desc+is%3Aissue+is%3Aopen+label%3ABug+musl).

In production environments, we recommend using FrankenPHP linked against glibc, compiled with an appropriate optimization level.

This can be achieved by using the Debian Docker images, using [our maintainer's .deb, .rpm, or .apk packages](https://pkgs.henderkes.com), or by [compiling FrankenPHP from sources](compile.md).

For leaner or more secure containers, you may want to consider [a hardened Debian image](docker.md#hardening-images) rather than Alpine.

## Go runtime configuration for FrankenPHP

FrankenPHP is written in Go.

In general, the Go runtime doesn't require any special configuration, but in certain circumstances,
specific configuration improves performance.

You likely want to set the `GODEBUG` environment variable to `cgocheck=0` (the default in the FrankenPHP Docker images).

If you run FrankenPHP in containers (Docker, Kubernetes, LXC...) and limit the memory available for the containers,
set the `GOMEMLIMIT` environment variable to the available amount of memory.

For more details, [read the Go runtime environment variables reference](https://pkg.go.dev/runtime#hdr-Environment_Variables) to get the most out of the runtime.

## `file_server`

By default, the `php_server` directive automatically sets up a file server to
serve static files (assets) stored in the root directory.

This feature is convenient, but comes with a cost.
To disable it, use the following config:

```caddyfile
php_server {
    file_server off
}
```

## `try_files`

Besides static files and PHP files, `php_server` will also try to serve your application's index
and directory index files (`/path/` -> `/path/index.php`). If you don't need directory indices,
you can disable them by explicitly defining `try_files` like this:

```caddyfile
php_server {
    try_files {path} index.php
    root /root/to/your/app # explicitly adding the root here allows for better caching
}
```

This can significantly reduce the number of unnecessary file operations (about 6% less CPU time per request for a Symfony app in worker mode).
A worker equivalent of the previous configuration would be:

```caddyfile
route {
    php_server { # use "php" instead of "php_server" if you don't need the file server at all
        root /root/to/your/app
        worker /path/to/worker.php {
            match * # send all requests directly to the worker
        }
    }
}
```

An alternate approach with 0 unnecessary file system operations would be to instead use the `php` directive and split
files from PHP by path. This approach works well if your entire application is served by one entry file.
An example [configuration](config.md#caddyfile-config) that serves static files behind an `/assets` folder could look like this:

```caddyfile
# Caddyfile: split static assets and PHP requests to skip filesystem lookups
route {
    @assets {
        path /assets/*
    }

    # everything behind /assets is handled by the file server
    file_server @assets {
        root /root/to/your/app
    }

    # everything that is not in /assets is handled by your index or worker PHP file
    rewrite index.php
    php {
        root /root/to/your/app # explicitly adding the root here allows for better caching
    }
}
```

## Avoid Caddyfile placeholders in hot paths

You can use [placeholders](https://caddyserver.com/docs/conventions#placeholders) in the `root` and `env` directives.
However, this prevents caching these values, and comes with a significant performance cost.

If possible, avoid placeholders in these directives.

## `resolve_root_symlink`

By default, if the document root is a symbolic link, it is automatically resolved by FrankenPHP (this is necessary for PHP to work properly).
If the document root is not a symlink, you can disable this feature.

```caddyfile
php_server {
    resolve_root_symlink false
}
```

This will improve performance if the `root` directive contains [placeholders](https://caddyserver.com/docs/conventions#placeholders).
The gain will be negligible in other cases.

## FrankenPHP logging performance

Logging is obviously very useful, but, by definition,
it requires I/O operations and memory allocations, which considerably reduces performance.
Make sure you [set the logging level](https://caddyserver.com/docs/caddyfile/options#log) correctly,
and only log what's necessary.

## PHP performance tuning for FrankenPHP

FrankenPHP uses the official PHP interpreter.
All usual PHP-related performance optimizations apply with FrankenPHP.

In particular:

- check that [OPcache](https://www.php.net/manual/book.opcache.php) is installed, enabled, and properly configured
- enable [Composer autoloader optimizations](https://getcomposer.org/doc/articles/autoloader-optimization.md)
- ensure that the `realpath` cache is big enough for the needs of your application
- use [preloading](https://www.php.net/manual/opcache.preloading.php)

For more details, read [the Symfony performance tuning documentation](https://symfony.com/doc/current/performance.html)
(most tips are useful even if you don't use Symfony).

### OPcache

The default OPcache limits are sized for small applications.
For a framework-based application in production, raise them:

```caddyfile
{
	frankenphp {
		php_ini {
			opcache.memory_consumption 256
			opcache.interned_strings_buffer 64
			opcache.max_accelerated_files 32531
			opcache.validate_timestamps 0
            opcache.jit_max_root_traces 4096
            opcache.jit_max_side_traces 256
            opcache.jit_max_exit_counters 32768
            opcache.jit_max_polymorphic_calls 4
		}
	}
}
```

With `opcache.validate_timestamps` set to `0`, PHP never checks whether scripts changed:
restart the FrankenPHP process after each deployment, since reloading the configuration or restarting the workers keeps the cached scripts.

### JIT

PHP ships with its [JIT compiler](https://www.php.net/manual/opcache.configuration.php#ini.opcache.jit) disabled.
Enabling the tracing JIT speeds up most applications, especially in worker mode:

```caddyfile
{
	frankenphp {
		php_ini {
			opcache.jit tracing
		}
	}
}
```

Measured on Linux with PHP 8.6, in CPU time per request:

| Application | Classic mode | Worker mode          |
| ----------- | ------------ | -------------------- |
| Symfony     | -5%          | -10% to -15%         |
| Laravel     | -6%          | -7% to -13% (Octane) |

The JIT stores compiled code in a 64 MB buffer by default (`opcache.jit_buffer_size`).
If `opcache_get_status()['jit']['buffer_free']` drops to `0`, the JIT stops compiling new code: raise the buffer size.

If you hit crashes with the JIT, disable it with `opcache.jit disable` and [report the bug](https://github.com/php/php-src/issues).

## Use canonical HTTP header names

FrankenPHP stores response headers in Go's canonical form:
the first letter and every letter following a hyphen are uppercase, the others are lowercase (`Content-Type`, `X-Request-Id`).
When a header name set with `header()`, or through a framework such as Symfony's `$response->headers->set()`, is lowercase,
Go allocates a canonical copy of it for every response.

```php
header('x-request-id: '.$id); // copied to "X-Request-Id" on every response
header('X-Request-Id: '.$id); // used as is
```

Each lowercase name costs about 15 ns and one small allocation per response.
The gain is small but free: header names are case-insensitive, and Apache and NGINX with PHP-FPM handle both spellings the same way.

Keep the usual spelling of names containing acronyms, such as `ETag` and `WWW-Authenticate`.

## Splitting the FrankenPHP thread pool for slow endpoints

It is common for applications to interact with slow external services, like an
API that tends to be unreliable under high load or consistently takes 10+ seconds to respond.
In such cases, it can be beneficial to split the thread pool to have dedicated "slow" pools.
This prevents the slow endpoints from consuming all server resources/threads and
limits the concurrency of requests going towards the slow endpoint, similar to a
connection pool.

```caddyfile
# Caddyfile: dedicated FrankenPHP thread pool for slow endpoints
example.com {
    php_server {
        root /app/public # the root of your application
        worker index.php {
            match /slow-endpoint/* # all requests with path /slow-endpoint/* are handled by this thread pool
            num 1 # minimum 1 threads for requests matching /slow-endpoint/*
            max_threads 20 # allow up to 20 threads for requests matching /slow-endpoint/*, if needed
        }
        worker index.php {
            match * # all other requests are handled separately
            num 1 # minimum 1 threads for other requests, even if the slow endpoints start hanging
            max_threads 20 # allow up to 20 threads for other requests, if needed
        }
    }
}
```

Generally, it's also advisable to handle very slow endpoints asynchronously, by using relevant mechanisms such as message queues.
