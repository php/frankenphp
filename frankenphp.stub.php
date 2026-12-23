<?php

/**
 * @generate-class-entries
 * @generate-legacy-arginfo 80200
 */

namespace {
    /** @var int */
    const FRANKENPHP_LOG_LEVEL_DEBUG = -4;

    /** @var int */
    const FRANKENPHP_LOG_LEVEL_INFO = 0;

    /** @var int */
    const FRANKENPHP_LOG_LEVEL_WARN = 4;

    /** @var int */
    const FRANKENPHP_LOG_LEVEL_ERROR = 8;

    function frankenphp_handle_request(callable $callback): bool {}

    function headers_send(int $status = 200): int {}

    function frankenphp_finish_request(): bool {}

    /**
     * @alias frankenphp_finish_request
     */
    function fastcgi_finish_request(): bool {}

    function frankenphp_request_headers(): array {}

    /**
     * @alias frankenphp_request_headers
     */
    function apache_request_headers(): array {}

    /**
     * @alias frankenphp_request_headers
    */
    function getallheaders(): array {}

    function frankenphp_response_headers(): array|bool {}

    /**
     * @alias frankenphp_response_headers
     */
    function apache_response_headers(): array|bool {}

    /**
     * @param string|string[] $topics The first topic is the canonical one, the others are alternate topics
     */
    function mercure_publish(string|array $topics, string $data = '', bool $private = false, ?string $id = null, ?string $type = null, ?int $retry = null): string {}

    /**
     * @param int $level The importance or severity of a log event. The higher the level, the more important or severe the event. For more details, see: https://pkg.go.dev/log/slog#Level
     * array<string, any> $context Values of the array will be converted to the corresponding Go type (if supported by FrankenPHP) and added to the context of the structured logs using https://pkg.go.dev/log/slog#Attr
     */
    function frankenphp_log(string $message, int $level = 0, array $context = []): void {}
}

namespace FrankenPHP {
    /**
     * EXPERIMENTAL: returns a copy of the snapshot last published in a vars
     * namespace, resolved within the current php_server, then among global
     * workers. Blocks until the publishing worker reached its ready point.
     * Throws if no background worker publishes the namespace, or if
     * background workers wait on each other in a cycle.
     */
    function get_vars(string $namespace): array {}

    /** Thrown when the request body cannot be read entirely */
    class RequestBodyException extends \Exception {}

    /** Thrown when reading a request body larger than the configured limit */
    class RequestBodyTooLargeException extends RequestBodyException {}

    /** Thrown when reading a request body that ended before its announced length, or timed out */
    class RequestBodyIncompleteException extends RequestBodyException {}

    /**
     * @strict-properties
     * @not-serializable
     *
     * EXPERIMENTAL: the background worker running the current thread, the
     * one point where its script and FrankenPHP meet. It implements
     * Io\Poll\Handle, so an Io\Poll\Context waits on it directly, the one
     * of PHP 8.6 or the one of symfony/polyfill-io-poll below that.
     */
    final class BackgroundWorker
    {
        private function __construct() {}

        /**
         * The background worker of the calling thread, the same object for
         * the whole run. It marks nothing, so the bootstrap can prepare
         * before ready(). Throws outside a background worker.
         */
        public static function current(): BackgroundWorker {}

        /**
         * The name of the worker, as declared or generated from the script
         * path: what tells apart the workers running the same script.
         */
        public function getName(): string {}

        /**
         * The ready point of the worker, the background analog of the first
         * frankenphp_handle_request(): the server start waits for it, and an
         * exit before it counts as a failure, unless FrankenPHP drained the
         * worker meanwhile. max_execution_time applies until this call and
         * not after. Later calls do nothing.
         */
        public function ready(): void {}

        /**
         * False once FrankenPHP drains the worker, on shutdown, reboot or
         * restart, so the script can leave its loop, and from then on. A
         * query, valid before ready() too.
         */
        public function isRunning(): bool {}

        /**
         * Sleeps until FrankenPHP needs the script, or the timeout in
         * seconds passes, without a limit when null, then returns
         * isRunning(). Valid before ready() too, so a bootstrap that
         * retries can leave on a drain.
         */
        public function wait(?float $timeout = null): bool {}

        /**
         * Not recommended: pass the worker itself to an Io\Poll\Context. The
         * stream is for the event loops that take one, until they accept
         * Io\Poll\Handle: it becomes readable when FrankenPHP needs the
         * script, its drain included. Reads return nothing at once, writes
         * fail, and feof() does not tell the drain, isRunning() does.
         * Closing it is safe: the next call hands out a fresh one.
         *
         * @return resource
         */
        public function getStream() {}

        /**
         * Returns the namespaces this background worker serves, as declared in
         * its configuration, valid before ready() so that the bootstrap can
         * publish whatever the configuration assigns it.
         *
         * @return array{vars: list<string>}
         */
        public function getNamespaces(): array {}

        /**
         * Publishes a snapshot in one of the vars namespaces of this background
         * worker: the array replaces the previous snapshot of that namespace,
         * atomically for readers, which get copies. Values must be null,
         * scalars, arrays or enums. Every declared namespace has to be
         * published before ready(), which refuses an unpublished one, so that
         * readers never wait for a snapshot.
         */
        public function setVars(string $namespace, array $vars): void {}
    }
}
