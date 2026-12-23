<?php

// HTTP worker echoing what identified it at boot, and in a request: the
// FRANKENPHP_WORKER flag as it always was, whether the background flag was
// set, and FRANKENPHP_WORKER_NAME.
$seen = static fn (): string => implode(' ', [
    $_SERVER['FRANKENPHP_WORKER'] ?? 'unset',
    isset($_SERVER['FRANKENPHP_WORKER_BACKGROUND']) ? 'background' : 'http',
    $_SERVER['FRANKENPHP_WORKER_NAME'] ?? 'unset',
]);
$boot = $seen();
$handler = static function () use ($boot, $seen) {
    echo "boot: $boot, request: ", $seen();
};
while (frankenphp_handle_request($handler)) {
}
