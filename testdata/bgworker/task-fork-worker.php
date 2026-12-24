<?php

// Bg worker forking while it holds a task: the child exits at once, which lets
// go of its copy of the handle, held by a frame only, and the parent completes
// the task a while later.
function run(?\FrankenPHP\ReceivedTask $task): bool
{
    if (null === $task) {
        return false;
    }
    if (0 === $pid = pcntl_fork()) {
        exit(0);
    }
    pcntl_waitpid($pid, $status);
    usleep(300_000);
    $task->complete(['result' => 'done']);

    return true;
}

$worker = \FrankenPHP\BackgroundWorker::current();
$worker->ready();
while ($worker->wait()) {
    while (run($worker->receive())) {
    }
}
