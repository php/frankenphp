<?php

$handler = static function () {
    $before = [
        'gateway_interface' => $_SERVER['GATEWAY_INTERFACE'] ?? null,
        'server_software' => $_SERVER['SERVER_SOFTWARE'] ?? null,
        'auth_type' => $_SERVER['AUTH_TYPE'] ?? null,
        'remote_ident' => $_SERVER['REMOTE_IDENT'] ?? null,
        'has_request_time' => isset($_SERVER['REQUEST_TIME'], $_SERVER['REQUEST_TIME_FLOAT']),
        'php_auth_user' => $_SERVER['PHP_AUTH_USER'] ?? null,
        'php_auth_pw' => $_SERVER['PHP_AUTH_PW'] ?? null,
        'remote_user' => $_SERVER['REMOTE_USER'] ?? null,
        'os_var_0' => $_SERVER['IMMUTABLE_TEST_VAR_0'] ?? null,
        'os_var_49' => $_SERVER['IMMUTABLE_TEST_VAR_49'] ?? null,
        'env_var_0' => $_ENV['IMMUTABLE_TEST_VAR_0'] ?? null,
        'env_count' => count($_ENV),
        'prepared_override' => $_SERVER['PREPARED_OVERRIDE'] ?? null,
        'prepared_getenv' => getenv('PREPARED_OVERRIDE'),
        'custom_header_0' => $_SERVER['HTTP_X_CUSTOM_0'] ?? null,
        'custom_header_79' => $_SERVER['HTTP_X_CUSTOM_79'] ?? null,
        'mutated_server' => $_SERVER['MUTATED_SERVER'] ?? null,
        'mutated_env' => $_ENV['MUTATED_ENV'] ?? null,
        'putenv_leak' => getenv('PUTENV_LEAK'),
    ];

    $_SERVER['GATEWAY_INTERFACE'] = 'mutated';
    unset($_SERVER['SERVER_SOFTWARE']);
    $_SERVER['MUTATED_SERVER'] = 'leaked';
    $_ENV['MUTATED_ENV'] = 'leaked';
    putenv('PUTENV_LEAK=leaked');

    echo json_encode($before, JSON_THROW_ON_ERROR);
};

while (frankenphp_handle_request($handler)) {
    gc_collect_cycles();
}
