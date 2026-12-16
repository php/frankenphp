<?php

$kept = null;

$handler = static function () use (&$kept) {
    if ($kept !== null) {
        fclose($kept);
    }

    $kept = fopen('php://input', 'r');
    stream_get_contents($kept);

    $bodies = 0;
    foreach (get_resources('stream') as $stream) {
        if (stream_get_meta_data($stream)['stream_type'] === 'TEMP') {
            $bodies++;
        }
    }

    echo $bodies;
};

while (frankenphp_handle_request($handler)) {
}
