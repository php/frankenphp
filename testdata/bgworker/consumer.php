<?php

// Bg worker reading another namespace while booting, writing the result (or
// the exception) to BG_SENTINEL, then publishing its own and parking.
set_time_limit(0);
try {
    $result = json_encode(frankenphp_get_vars($_SERVER['BG_CONSUME']));
} catch (\Throwable $e) {
    $result = get_class($e) . ': ' . $e->getMessage();
}
file_put_contents($_SERVER['BG_SENTINEL'], $result);
$worker = \FrankenPHP\BackgroundWorker::current();
foreach ($worker->getNamespaces()['vars'] as $namespace) {
    $worker->setVars($namespace, ['consumed' => $result]);
}
$worker->ready();
$stream = $worker->getStream();
while ($worker->isRunning()) {
    $read = [$stream];
    $write = $except = null;
    stream_select($read, $write, $except, null);
}
