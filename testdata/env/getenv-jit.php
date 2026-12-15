<?php

require_once __DIR__.'/../_executor.php';

return function () {
    putenv('FRANKENPHP_GETENV_JIT=secret');

    $reuse = [];
    for ($i = 0; $i < 100; $i++) {
        // discarding the result lets JIT code free it
        if (!getenv('FRANKENPHP_GETENV_JIT')) {
            echo "missing\n";
        }
        // same size as "secret", to take a freed slot
        $reuse[] = "xxxxx$i";
    }

    echo getenv('FRANKENPHP_GETENV_JIT');
};
