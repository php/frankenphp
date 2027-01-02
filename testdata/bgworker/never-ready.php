<?php

// Bg worker that parks on its stream without ever calling ready(): it selects
// until the drain, so only the boot timeout can end the wait Init() is in.
// With BG_FAIL_UNTIL, its first boots crash before that, counted in
// BG_COUNT_FILE. With BG_SLEEP, it sleeps instead, out of the drain's reach;
// "then ready" gets it to ready() right after, and to a loop that never looks
// at the drain.
set_time_limit(0);
if (isset($_SERVER['BG_FAIL_UNTIL'])) {
    $count = (int) @file_get_contents($_SERVER['BG_COUNT_FILE']) + 1;
    file_put_contents($_SERVER['BG_COUNT_FILE'], (string) $count);
    if ($count <= (int) $_SERVER['BG_FAIL_UNTIL']) {
        exit(1);
    }
}
if (isset($_SERVER['BG_SLEEP'])) {
    sleep(60);
    if ('then ready' === $_SERVER['BG_SLEEP']) {
        \FrankenPHP\BackgroundWorker::current()->ready();
        while (true) {
            usleep(1000);
        }
    }
}
$read = [\FrankenPHP\BackgroundWorker::current()->getStream()];
$write = $except = null;
stream_select($read, $write, $except, null);
