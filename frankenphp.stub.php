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
     * workers. Until the snapshot changes, the copy is handed out again for
     * the rest of the request, or of the run of a worker script. Blocks until
     * the publishing worker reached its ready point. Throws if no background
     * worker publishes the namespace, or if background workers wait on each
     * other in a cycle.
     */
    function get_vars(string $namespace): array {}

    /**
     * EXPERIMENTAL: sends a task to the background worker that receives the
     * namespace, resolved like the ones of get_vars(). It queues the task and
     * returns, without waiting for a thread to pick it up: a thread has
     * $pickupTimeout seconds to do so, without a limit when null. Values of
     * the payload must be null, scalars, arrays or enums. Throws if no
     * background worker receives the namespace, and a
     * TaskQueueFullException once the queue of the worker is full, see
     * max_queued_tasks.
     */
    #[\NoDiscard(message: "as dropping the task abandons it, call detach() to let it run on its own")]
    function send_task(string $namespace, array $payload, ?float $pickupTimeout = 30.0): SentTask {}

    /** Thrown when the request body cannot be read entirely */
    class RequestBodyException extends \Exception {}

    /** Thrown when reading a request body larger than the configured limit */
    class RequestBodyTooLargeException extends RequestBodyException {}

    /** Thrown when reading a request body that ended before its announced length, or timed out */
    class RequestBodyIncompleteException extends RequestBodyException {}

    /** EXPERIMENTAL: what the failures of a task extend */
    abstract class TaskException extends \RuntimeException {}

    /** The queue of the worker is full: the task was not sent */
    final class TaskQueueFullException extends TaskException {}

    /** No thread picked the task up in time: it never started */
    final class TaskPickupTimeoutException extends TaskException {}

    /** The shutdown, or a restart of the sender's thread, ended the wait for a thread: the task never started */
    final class TaskCancelledException extends TaskException {}

    /** The worker let go of the task without completing it, by abort(), a dropped handle or a crash: it may have partly run */
    final class TaskAbortedException extends TaskException {}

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
         * @return array{vars: list<string>, tasks: list<string>}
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

        /**
         * Dequeues a task sent to this background worker, or null when there
         * is none, before ready(), or once FrankenPHP drained the worker, so
         * that a loop draining the queue ends. It never waits: each task sent
         * wakes one thread of the worker, in wait() or through the worker's
         * handle, so a script calls this once woken, until null; a wake-up is
         * not a count, and null after one is expected in a pool. The null
         * takes back the wake-ups of the handle and re-arms it.
         */
        public function receive(): ?ReceivedTask {}
    }

    /**
     * EXPERIMENTAL: the sender's side of a task, handed out by send_task(),
     * an Io\Poll\Handle. The task stays queued for as long as this
     * object lives, or on its own once detached, until a thread picks it up:
     * past the pickup timeout it leaves the queue and read() throws.
     *
     * @strict-properties
     * @not-serializable
     */
    final class SentTask
    {
        private function __construct() {}

        /**
         * The next update published by the worker, waiting for it, or null
         * once the task is complete. Throws a TaskException when it fails: no
         * thread picked it up in time, the shutdown came first, or the worker
         * let go of it without completing it.
         * The wait has no timeout: one that must end goes through a poll
         * context or stream_select() first, which take one.
         */
        public function read(): ?array {}

        /**
         * The stream to wait on, alone or with other tasks: it becomes
         * readable when an update is there and reaches EOF when the task
         * ends. Only waiting on it is supported: a read on it returns
         * nothing, at once, the updates come through read(). Closing it is
         * safe: the handle hands out a fresh one. Past the end of the task,
         * the stream the script took last comes back closed, and asking for a
         * first one throws.
         *
         * @return resource
         */
        public function getStream() {}

        /**
         * Gives up on the task: it leaves the queue if no thread picked it up
         * yet, and the worker's next update() returns false otherwise.
         * Dropping the handle does the same, unless the task is detached.
         */
        public function abandon(): void {}

        /**
         * Lets the task run without its sender: it outlives the handle and
         * the request, has no pickup timeout anymore, and what the worker
         * sends back is discarded. It waits for a thread in memory: a restart
         * of the workers keeps it queued, the shutdown loses it, with a warning
         * in the logs. Throws a TaskException when the task left the queue
         * already without a thread to run it, on its pickup timeout notably.
         * The other methods have no task to work on
         * from there: read() throws and abandon() does nothing.
         */
        public function detach(): void {}
    }

    /**
     * EXPERIMENTAL: the worker's side of a task, handed out by
     * BackgroundWorker::receive(), an Io\Poll\Handle. Only complete()
     * completes the task: abort(), dropping the handle or ending the run
     * aborts it, which the sender is told about.
     *
     * @strict-properties
     * @not-serializable
     */
    final class ReceivedTask
    {
        private function __construct() {}

        /**
         * The payload the sender passed.
         */
        public function getPayload(): array {}

        /**
         * The task namespace the sender addressed, one of those the worker
         * declares.
         */
        public function getNamespace(): string {}

        /**
         * Publishes an update for the sender, which reads it with read().
         * Values must be null, scalars, arrays or enums. It never waits:
         * the updates the sender has not read yet are kept for it, without
         * a bound. False when the sender gave up, for a long task to stop;
         * true for a detached task, whose updates are discarded.
         */
        public function update(array $data): bool {}

        /**
         * Completes the task, with a last update when one is given: the
         * sender's read() returns it, then null. It never waits. False when
         * the sender gave up, not when it detached the task.
         */
        public function complete(?array $data = null): bool {}

        /**
         * Lets go of the task without completing it: the sender's read()
         * throws. Dropping the handle does the same, once nothing holds it
         * anymore.
         */
        public function abort(): void {}

        /**
         * The stream to wait on: it reaches EOF when the sender abandons the
         * task, for stream_select() and feof(). Only waiting on it is
         * supported. Closing it is safe: the handle hands out a fresh one.
         * Past the end of the task, the stream the script took last comes
         * back closed, and asking for a first one throws.
         *
         * @return resource
         */
        public function getStream() {}
    }
}
