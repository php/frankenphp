<?php

// Reaches its ready point on its first run only: every later run crashes
// before its first tick. Runs are counted in BG_COUNT_FILE.
set_time_limit(0);
$count = (int) @file_get_contents($_SERVER['BG_COUNT_FILE']) + 1;
file_put_contents($_SERVER['BG_COUNT_FILE'], (string) $count);
if ($count > 1) {
    exit(1);
}
$handle = new \FrankenPHP\WorkerHandle();
while ($handle->tick(null)) {
}
