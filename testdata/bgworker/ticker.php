<?php

// Bg worker publishing a new snapshot every 10 milliseconds, the tick field
// counting them.
set_time_limit(0);
$worker = \FrankenPHP\BackgroundWorker::current();
$namespace = $worker->getNamespaces()['vars'][0];
$tick = 0;
$worker->setVars($namespace, ['tick' => $tick]);
$worker->ready();
while ($worker->wait(0.01)) {
    $worker->setVars($namespace, ['tick' => ++$tick]);
}
