<?php

// Reports what the stream of the worker does: quiet until the drain, ready()
// included since nothing is written at start, reads returning nothing at once
// and writes failing. Once drained, it is readable and isRunning() says false.
// Writes what it saw to BG_SENTINEL.
$worker = \FrankenPHP\BackgroundWorker::current();
$stream = $worker->getStream();
$poll = static function () use ($stream): string {
    $read = [$stream];
    $write = $except = null;

    return stream_select($read, $write, $except, 0) > 0 ? 'readable' : 'quiet';
};

$seen = ['start:' . $poll()];
$worker->ready();
$seen[] = 'after ready:' . $poll();
$seen[] = 'read:' . var_export(fread($stream, 10), true);
$seen[] = 'write:' . var_export(@fwrite($stream, 'x'), true);
file_put_contents($_SERVER['BG_SENTINEL'], implode(' ', $seen));

$worker->wait();
$seen[] = 'drained:' . $poll() . ' running:' . var_export($worker->isRunning(), true);
file_put_contents($_SERVER['BG_SENTINEL'], implode(' ', $seen));
