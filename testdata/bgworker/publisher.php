<?php

// Bg worker publishing a snapshot in its vars namespace, then parking.
// BG_PUBLISH_DELAY_MS delays the publication so readers booting concurrently
// have to wait for it, BG_PUBLISH_BLOB_MB adds a string of that size to it.
set_time_limit(0);
if (!empty($_SERVER['BG_PUBLISH_DELAY_MS'])) {
    usleep(1000 * (int) $_SERVER['BG_PUBLISH_DELAY_MS']);
}
$worker = \FrankenPHP\BackgroundWorker::current();
$worker->setVars($worker->getNamespaces()['vars'][0], [
    'answer' => 42,
    'value' => $_SERVER['BG_PUBLISH_VALUE'] ?? 'default',
    'nested' => ['a' => 1, 'list' => [true, null, 1.5, 'x']],
    'worker' => $worker->getName(),
] + (empty($_SERVER['BG_PUBLISH_BLOB_MB']) ? [] : ['blob' => str_repeat('x', $_SERVER['BG_PUBLISH_BLOB_MB'] << 20)]));
$worker->ready();
$stream = $worker->getStream();
while ($worker->isRunning()) {
    $read = [$stream];
    $write = $except = null;
    stream_select($read, $write, $except, null);
}
