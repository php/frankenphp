<?php

while (frankenphp_handle_request(static function ($message) {
    $id = 42;

    return [&$message, &$id, null, false, 1.5, &$id, &$message];
})) {}
