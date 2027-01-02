<?php

// The error paths of the task handles, from a request thread.
$cases = [
    'unknown' => fn () => \FrankenPHP\send_task('nope', []),
    'payload' => fn () => \FrankenPHP\send_task('echo', ['object' => new stdClass()]),
    'timeout' => fn () => \FrankenPHP\send_task('echo', [], -1),
    'big' => fn () => ini_set('memory_limit', '64M') && \FrankenPHP\send_task('echo', array_fill(0, 100, str_repeat('x', 1 << 20))),
    'sent' => fn () => new \FrankenPHP\SentTask(),
    'received' => fn () => new \FrankenPHP\ReceivedTask(),
    'worker' => fn () => \FrankenPHP\BackgroundWorker::current(),
];
// PHP 8.5 and above warn before the call, which this handler then prevents
set_error_handler(static fn (int $type, string $message) => throw new \ErrorException($message));
$cases['ignored'] = static function () {
    \FrankenPHP\send_task('nope', []);
};
foreach ($cases as $name => $case) {
    try {
        $case();
        echo $name, ": no exception\n";
    } catch (\Throwable $e) {
        echo $name, ': ', get_class($e), ': ', $e->getMessage(), "\n";
    }
}
