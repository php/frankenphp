<?php

// Records how a forked child that uses the handle ends: "child-safe" when every
// method throws, as only the forking thread survives in the child, not Go.
if (!function_exists('pcntl_fork')) {
    file_put_contents($_SERVER['BG_SENTINEL'], 'pcntl-unavailable');
    \FrankenPHP\BackgroundWorker::current()->ready();

    return;
}

$worker = \FrankenPHP\BackgroundWorker::current();
$worker->ready();

$pid = pcntl_fork();
if ($pid === 0) {
    $calls = [
        $worker->getName(...),
        $worker->ready(...),
        $worker->isRunning(...),
        fn () => $worker->wait(0),
        $worker->getStream(...),
    ];
    foreach ($calls as $i => $call) {
        try {
            $call();
            exit($i + 1);
        } catch (\LogicException) {
        }
    }
    exit(0);
}

$deadline = microtime(true) + 3;
$result = 'child-timeout';
do {
    if (pcntl_waitpid($pid, $status, WNOHANG) === $pid) {
        $result = pcntl_wifexited($status) && pcntl_wexitstatus($status) === 0 ? 'child-safe' : 'child-unsafe '.$status;
        break;
    }
    usleep(1000);
} while (microtime(true) < $deadline);

if ($result === 'child-timeout') {
    posix_kill($pid, SIGKILL);
    pcntl_waitpid($pid, $status);
}

file_put_contents($_SERVER['BG_SENTINEL'], $result);
$worker->wait();
