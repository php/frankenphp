<?php

$before = [
    'getenv' => getenv(),
    'env' => $_ENV,
    'gateway_interface' => $_SERVER['GATEWAY_INTERFACE'] ?? null,
    'server_software' => $_SERVER['SERVER_SOFTWARE'] ?? null,
    'auth_type' => $_SERVER['AUTH_TYPE'] ?? null,
    'remote_ident' => $_SERVER['REMOTE_IDENT'] ?? null,
    'mutated_server' => $_SERVER['MUTATED_SERVER'] ?? null,
];

putenv('REQUEST_LOCAL_ENV=leaked');
$_ENV['MUTATED_ENV'] = 'leaked';
$_SERVER['MUTATED_SERVER'] = 'leaked';

echo json_encode($before, JSON_THROW_ON_ERROR);
