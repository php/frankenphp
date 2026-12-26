<?php

// Waits in wait(), BG_TIMEOUT seconds at most, without a limit when it is
// "null": each line of BG_SENTINEL is a return of wait(), with the
// milliseconds it took.
$worker = \FrankenPHP\BackgroundWorker::current();
$timeout = 'null' === $_SERVER['BG_TIMEOUT'] ? null : (float) $_SERVER['BG_TIMEOUT'];
try {
    $worker->wait(-1.0);
} catch (\ValueError $e) {
    file_put_contents($_SERVER['BG_SENTINEL'], $e->getMessage() . "\n", FILE_APPEND);
}
$worker->ready();
do {
    $start = hrtime(true);
    $running = $worker->wait($timeout);
    file_put_contents($_SERVER['BG_SENTINEL'], sprintf("%s %d\n", $running ? 'wait' : 'drained', (hrtime(true) - $start) / 1e6), FILE_APPEND);
} while ($running);
