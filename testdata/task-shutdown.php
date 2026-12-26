<?php

// Occupies the only thread of the worker (touching the file given as mark
// at pickup, and keeping the handle so the worker stays busy), then waits
// without timeout for the answer to a second task. A shutdown lets it come, a
// restart drains the calling thread and ends that wait.
try {
    $slow = \FrankenPHP\send_task('echo', ['input' => 'slow', 'sleep_ms' => 1500, 'mark' => $_GET['mark']]);
    $never = \FrankenPHP\send_task('echo', ['input' => 'never'], null);
    $never->read();
    echo 'picked up';
} catch (\Throwable $e) {
    echo get_class($e), ': ', $e->getMessage();
}
