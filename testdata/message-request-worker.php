<?php

while (frankenphp_handle_request(function ($message) {
    $headers = apache_request_headers();
    $body = file_get_contents('php://input');
    if ($message === 'finish') {
        frankenphp_finish_request();
    }

    return count($headers) . ':' . strlen($body);
})) {
    // continue handling requests
}
