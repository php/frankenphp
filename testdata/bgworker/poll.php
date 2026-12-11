<?php

// Bg worker waiting through the poll API of PHP 8.6: the worker goes into the
// context as is, no stream in sight. It writes the backend to BG_SENTINEL once
// ready, then parks.
set_time_limit(0);
$worker = \FrankenPHP\BackgroundWorker::current();
$poll = new \Io\Poll\Context();
$poll->add($worker, [\Io\Poll\Event::Read]);
$worker->ready();
while ($worker->isRunning()) {
    file_put_contents($_SERVER['BG_SENTINEL'], $poll->getBackend()->name);
    $poll->wait();
}
