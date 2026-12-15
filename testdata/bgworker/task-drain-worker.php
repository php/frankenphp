<?php

// Bg worker holding the task whose input is "held" until FrankenPHP drains
// it, touching the mark file once it holds it, then telling in BG_SENTINEL
// whether receive() still hands out the task queued behind it.
set_time_limit(0);
$worker = \FrankenPHP\BackgroundWorker::current();
$worker->ready();
while ($worker->wait()) {
    while ($task = $worker->receive()) {
        $payload = $task->getPayload();
        if ('held' !== ($payload['input'] ?? '')) {
            $task->complete(['result' => 'processed:' . ($payload['input'] ?? '')]);
            continue;
        }
        touch($payload['mark']);
        while ($worker->wait(0.05)) {
        }
        file_put_contents($_SERVER['BG_SENTINEL'], null === $worker->receive() ? 'nothing after the drain' : 'a task after the drain');
        $task->complete();
    }
}
