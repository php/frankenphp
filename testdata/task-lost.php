<?php

// Detaches tasks the worker lets go of, by dropping their handle, or aborts:
// before the worker gets to each, then once it is done with it.
foreach (['drop', 'abort'] as $end) {
    \FrankenPHP\send_task('echo', [$end => 1])->detach();

    $task = \FrankenPHP\send_task('echo', [$end => 1]);
    $read = [$task->getStream()];
    $write = $except = null;
    echo $end, ': ', stream_select($read, $write, $except, 5), "\n";
    $task->detach();
}
