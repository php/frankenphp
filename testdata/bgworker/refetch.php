<?php

// Bg worker checking the stream of the worker: asking twice gives the same
// stream, closing it and asking again gives a fresh one, current() hands out
// the same object, so the same stream too, and the drain reaches the script
// through it. Writes what it saw to BG_SENTINEL, then parks.
$worker = \FrankenPHP\BackgroundWorker::current();
$first = $worker->getStream();
$again = $worker->getStream();
$result = $first === $again ? 'same' : 'different';
fclose($first);
$third = $worker->getStream();
$result .= $third === $first ? ' then same' : ' then fresh';
$other = \FrankenPHP\BackgroundWorker::current()->getStream();
$result .= $other === $third ? ' then shared' : ' then its own';
file_put_contents($_SERVER['BG_SENTINEL'], $result);
$worker->ready();
$read = [$third];
$write = $except = null;
stream_select($read, $write, $except, null);
