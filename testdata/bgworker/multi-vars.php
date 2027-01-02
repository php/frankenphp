<?php

// Bg worker publishing every vars namespace it declares, each snapshot naming
// its namespace and listing them all, then parking.
set_time_limit(0);
$worker = \FrankenPHP\BackgroundWorker::current();
$namespaces = $worker->getNamespaces();
foreach ($namespaces['vars'] as $namespace) {
    $worker->setVars($namespace, ['namespace' => $namespace, 'all' => $namespaces]);
}
$worker->ready();
$stream = $worker->getStream();
while ($worker->isRunning()) {
    $read = [$stream];
    $write = $except = null;
    stream_select($read, $write, $except, null);
}
