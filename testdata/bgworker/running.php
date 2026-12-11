<?php

// Records what isRunning() returns: true before ready() and after it while
// running, then false twice once drained, the second one proving the drain
// sticks.
$worker = \FrankenPHP\BackgroundWorker::current();
$seen = [];
$seen[] = $worker->isRunning() ? 'true' : 'false';
$worker->ready();
$seen[] = $worker->isRunning() ? 'true' : 'false';
file_put_contents($_SERVER['BG_SENTINEL'], implode(' ', $seen));

$read = [$worker->getStream()];
$write = $except = null;
stream_select($read, $write, $except, null);

$seen[] = $worker->isRunning() ? 'true' : 'false';
$seen[] = $worker->isRunning() ? 'true' : 'false';
file_put_contents($_SERVER['BG_SENTINEL'], implode(' ', $seen));
