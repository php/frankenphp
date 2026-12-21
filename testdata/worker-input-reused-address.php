<?php

$input = null;
$memory = null;

$handler = static function () use (&$input, &$memory) {
    switch ($_GET['step'] ?? '') {
        case 'keep':
            $input = fopen('php://input', 'r');
            stream_get_contents($input);
            break;

        case 'close':
            fclose($input);
            $bodies = array_filter(
                get_resources('stream'),
                static fn ($stream) => stream_get_meta_data($stream)['stream_type'] === 'TEMP',
            );
            array_map('fclose', $bodies);
            $memory = fopen('php://memory', 'w+');
            break;

        case 'check':
            echo is_resource($memory) ? 'open' : 'closed';
            break;
    }
};

while (frankenphp_handle_request($handler)) {
}
