<?php

while (frankenphp_handle_request(static function (): void {
    $out = [
        'get' => $_GET,
        'post' => $_POST,
        'cookie' => $_COOKIE,
        'files' => array_map(static fn (array $f): string => $f['name'] ?? '', $_FILES),
        'request' => $_REQUEST,
    ];

    if (isset($_SERVER['HTTP_X_MUTATE'])) {
        $_GET['mutated'] = 'g';
        $_POST['mutated'] = 'p';
        $_COOKIE['mutated'] = 'c';
        $_FILES['mutated'] = ['name' => 'f'];
        $out['after_mutate'] = [
            'get' => $_GET['mutated'],
            'post' => $_POST['mutated'],
            'cookie' => $_COOKIE['mutated'],
            'files' => $_FILES['mutated']['name'],
        ];
    }

    echo json_encode($out, JSON_THROW_ON_ERROR);
})) {
}
