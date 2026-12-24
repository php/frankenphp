<?php

// The garbage collector frees a cycle holding the only reference the script
// has on the worker, while the destructor of another one asks for that worker
// again: what it got is still the worker afterwards. Writes what it saw to
// BG_SENTINEL, then parks.
final class Holder
{
    public ?object $self = null;
    public ?object $worker = null;
}

final class Asker
{
    public ?object $self = null;

    public function __destruct()
    {
        $GLOBALS['kept'] = \FrankenPHP\BackgroundWorker::current();
    }
}

$holder = new Holder();
$holder->self = $holder;
$holder->worker = \FrankenPHP\BackgroundWorker::current();
$asker = new Asker();
$asker->self = $asker;
unset($holder, $asker);
gc_collect_cycles();

$worker = \FrankenPHP\BackgroundWorker::current();
file_put_contents($_SERVER['BG_SENTINEL'], $kept === $worker ? 'same' : 'different');
$worker->ready();
$worker->wait();
