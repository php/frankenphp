<?php

// Waits on the stream of a task whose worker forks, then reads the result: the
// child must not make the stream readable, or end the task.
if (!function_exists('pcntl_fork')) {
    echo 'no pcntl';

    return;
}
try {
    $start = hrtime(true);
    $task = \FrankenPHP\send_task('fork', []);
    $read = [$task->getStream()];
    $write = $except = null;
    $ready = stream_select($read, $write, $except, 5);
    $ms = (hrtime(true) - $start) / 1e6;
    echo $ready, ' ready ', $ms >= 250 ? 'with the result' : "after {$ms}ms", "\n", $task->read()['result'];
} catch (\Throwable $e) {
    echo get_class($e), ': ', $e->getMessage();
}
