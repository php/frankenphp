<?php

// Bg worker reporting what its BackgroundWorker implements: Io\Poll\Handle comes from
// the poll API on 8.6, from FrankenPHP below it.
set_time_limit(0);
$worker = \FrankenPHP\BackgroundWorker::current();
file_put_contents($_SERVER['BG_SENTINEL'], json_encode([
    'handle' => $worker instanceof \Io\Poll\Handle,
    'internal' => (new ReflectionClass(\Io\Poll\Handle::class))->isInternal(),
]));
$worker->ready();
$stream = $worker->getStream();
while ($worker->isRunning()) {
    $read = [$stream];
    $write = $except = null;
    stream_select($read, $write, $except, null);
}
