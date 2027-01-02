<?php

// Sends as many tasks as the pool has threads waiting, in a row: none of them
// waits for a thread, whatever max_queued_tasks says.
usleep(100_000);
$tasks = [];
try {
    for ($i = 0; $i < 4; ++$i) {
        $tasks[] = \FrankenPHP\send_task('pool', ['input' => (string) $i, 'sleep_ms' => 50]);
    }
    foreach ($tasks as $task) {
        echo $task->read()['result'], "\n";
    }
} catch (\Throwable $e) {
    echo get_class($e), ': ', $e->getMessage();
}
