<?php

// Bg worker whose bootstrap waits for the BG_GO file before declaring itself
// ready, and leaves on a drain meanwhile, as a bootstrap that retries does.
set_time_limit(0);
$worker = \FrankenPHP\BackgroundWorker::current();
while (!file_exists($_SERVER['BG_GO'])) {
    if (!$worker->wait(0.05)) {
        // drained during the bootstrap: a clean stop
        return;
    }
}
$worker->ready();
$worker->wait();
