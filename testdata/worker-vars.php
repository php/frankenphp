<?php

// Classic request echoing the variables that tell a worker what it is, in
// $_SERVER and getenv(): none of them applies here.
echo json_encode(array_map(static fn (string $name): array => [
    $_SERVER[$name] ?? null,
    getenv($name),
], ['worker' => 'FRANKENPHP_WORKER', 'background' => 'FRANKENPHP_WORKER_BACKGROUND', 'name' => 'FRANKENPHP_WORKER_NAME']));
