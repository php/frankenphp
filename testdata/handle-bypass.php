<?php

// BackgroundWorker::current() is the only way to a worker object: new,
// unserialize() and Reflection are refused, and current() itself refuses to
// run outside a background worker, since reaching the Go side from a request
// thread panics and takes the process with it.
$report = static function (string $what, callable $attempt): void {
    try {
        $result = $attempt();
        echo $what, ': ', get_debug_type($result), "\n";
    } catch (\Throwable $e) {
        echo $what, ': ', get_class($e), ': ', $e->getMessage(), "\n";
    }
};

$report('unserialize', static fn () => unserialize('O:27:"FrankenPHP\BackgroundWorker":0:{}'));
$report('reflection', static fn () => (new ReflectionClass(\FrankenPHP\BackgroundWorker::class))->newInstanceWithoutConstructor());
$report('construct', static fn () => new \FrankenPHP\BackgroundWorker());
$report('current', static fn () => \FrankenPHP\BackgroundWorker::current());
