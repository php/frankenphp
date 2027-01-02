<?php

while (frankenphp_handle_request(static function ($message) {
    $items = [1, 2, 3];
    unset($items[1]);

    $result = ['first' => $message, 'removed' => null, 'last' => $items];
    unset($result['removed']);

    return $result;
})) {}
