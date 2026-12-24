<?php

// Long-lived bg worker relying on the engine for its parking: it does not
// call set_time_limit(0), so max_execution_time must not cut the run short
// once it is ready, and it waits without a timeout of its own, so
// default_socket_timeout must not end the wait either. Counts its runs in
// BG_COUNT_FILE, so anything that interrupts the wait shows up as a second
// line.
file_put_contents($_SERVER['BG_COUNT_FILE'], "run\n", FILE_APPEND);
$worker = \FrankenPHP\BackgroundWorker::current();
$worker->ready();
$worker->wait();
