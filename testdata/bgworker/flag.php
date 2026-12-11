<?php

// Bg worker writing the worker variables as it sees them, $_SERVER and
// getenv() alike, and its name, so the test can assert their exact values,
// then parking.
set_time_limit(0);
$worker = \FrankenPHP\BackgroundWorker::current();
file_put_contents($_SERVER['BG_SENTINEL'], var_export([
    'worker' => $_SERVER['FRANKENPHP_WORKER'] ?? 'unset',
    'background' => $_SERVER['FRANKENPHP_WORKER_BACKGROUND'] ?? 'unset',
    'name_var' => $_SERVER['FRANKENPHP_WORKER_NAME'] ?? 'unset',
    'getenv' => json_encode([getenv('FRANKENPHP_WORKER'), getenv('FRANKENPHP_WORKER_BACKGROUND'), getenv('FRANKENPHP_WORKER_NAME')]),
    'name' => $worker->getName(),
], true));
$worker->ready();
$stream = $worker->getStream();
while ($worker->isRunning()) {
    $read = [$stream];
    $write = $except = null;
    stream_select($read, $write, $except, null);
}
