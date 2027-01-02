<?php

// Bg worker publishing a value outside the whitelist, then one whose copy
// exceeds memory_limit, then in a namespace it does not declare, writing the
// exceptions to BG_SENTINEL, then publishing its own namespace and parking.
set_time_limit(0);
$worker = \FrankenPHP\BackgroundWorker::current();
$namespace = $worker->getNamespaces()['vars'][0];
$errors = [];
try {
    $worker->setVars($namespace, ['object' => new stdClass()]);
} catch (\Throwable $e) {
    $errors[] = get_class($e) . ': ' . $e->getMessage();
}
// one megabyte shared a hundred times: a hundred copies once persisted
ini_set('memory_limit', '64M');
try {
    $worker->setVars($namespace, array_fill(0, 100, str_repeat('x', 1 << 20)));
} catch (\Throwable $e) {
    $errors[] = get_class($e) . ': ' . $e->getMessage();
}
try {
    $worker->setVars('undeclared', []);
} catch (\Throwable $e) {
    $errors[] = get_class($e) . ': ' . $e->getMessage();
}
file_put_contents($_SERVER['BG_SENTINEL'], implode("\n", $errors));
$worker->setVars($namespace, []);
$worker->ready();
$stream = $worker->getStream();
while ($worker->isRunning()) {
    $read = [$stream];
    $write = $except = null;
    stream_select($read, $write, $except, null);
}
