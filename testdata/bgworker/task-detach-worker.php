<?php

// Holds each task until the go file is there, or the drain: it lets go of the
// task then. One JSON line per task lands in BG_SENTINEL: what the worker sees
// of a sender that detached it.
$worker = \FrankenPHP\BackgroundWorker::current();
$worker->ready();
while ($worker->wait()) {
    while ($task = $worker->receive()) {
        $payload = $task->getPayload();
        $task->update(['picked' => true]);
        touch($payload['picked']);
        while (!file_exists($payload['go'])) {
            // not wait(), which returns at once while tasks are queued
            usleep(1000);
            if (!$worker->isRunning()) {
                break 3;
            }
        }
        $read = [$task->getStream()];
        $write = $except = null;
        file_put_contents($_SERVER['BG_SENTINEL'], json_encode([
            'input' => $payload['input'],
            'readable' => stream_select($read, $write, $except, 0),
            'eof' => feof($task->getStream()),
            'update' => $task->update(['step' => 1]),
            'complete' => $task->complete(['result' => 'nobody reads it']),
        ])."\n", FILE_APPEND);
    }
}
