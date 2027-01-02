<?php

try {
    echo json_encode(FrankenPHP\get_vars($_GET['ns'] ?? 'publisher'));
} catch (\Throwable $e) {
    echo get_class($e) . ': ' . $e->getMessage();
}
