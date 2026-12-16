<?php

$handled = 0;
$after = 0;
$handler = static function () use (&$handled, &$after) {
    $handled++;
    echo "handled=$handled after=$after";
};

while (frankenphp_handle_request($handler)) {
    $after++;
}
