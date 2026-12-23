<?php

// HTTP worker whose bootstrap goes on for BOOT_SECONDS within a single run, as
// one retrying a dependency does, then serves; LEFT gets written once
// frankenphp_handle_request() returned false. With IGNORES_FALSE, the script
// goes on calling it whatever it returns.
$until = microtime(true) + (float) $_SERVER['BOOT_SECONDS'];
while (microtime(true) < $until) {
    usleep(10_000);
}
while (frankenphp_handle_request(static function (): void {
    echo 'served';
}) || !empty($_SERVER['IGNORES_FALSE'])) {
}
touch($_SERVER['LEFT']);
