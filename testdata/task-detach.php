<?php

// Detaches tasks while the only thread of the worker holds the first one, which
// it does until the go file is there. case picks the scenario:
// - queued: one task a thread took already, with an update unread, and one
//   still queued, whose pickup timeout is over before the thread is free;
// - late request: the request goes on until the go file is there, then sends a
//   last task;
// - late: the task left the queue on its pickup timeout before detach();
// - methods: what the methods of the handle do once the task is detached;
// - race: detach() as the pickup timeout ends, many times over: it either
//   throws or the task runs, the script counts the former.
$send = static fn (string $input, ?float $timeout = null) => \FrankenPHP\send_task('echo', ['input' => $input, 'picked' => $_GET['picked'], 'go' => $_GET['go']], $timeout);

try {
    $held = $send('held');
    for ($i = 0; !file_exists($_GET['picked']) && $i < 5000; ++$i) {
        usleep(1000);
    }

    switch ($_GET['case']) {
        case 'queued':
            $send('queued', 0.05)->detach();
            $held->detach();
            echo 'detached';
            break;

        case 'late request':
            $held->detach();
            while (!file_exists($_GET['go'])) {
                usleep(1000);
            }
            $send('last')->detach();
            echo 'detached';
            break;

        case 'late':
            $held->detach();
            $late = $send('late', 0.02);
            usleep(100_000);
            foreach (['detach', 'read'] as $method) {
                try {
                    $late->$method();
                    echo $method, ": ok\n";
                } catch (\RuntimeException $e) {
                    echo $method, ': ', get_class($e), ': ', $e->getMessage(), "\n";
                }
            }
            break;

        case 'methods':
            $stream = $held->getStream();
            $held->detach();
            foreach (['read', 'getStream', 'detach', 'abandon'] as $method) {
                try {
                    $result = $held->$method();
                    echo $method, ': ', null === $result ? 'ok' : get_debug_type($result), "\n";
                } catch (\LogicException $e) {
                    echo $method, ': ', $e->getMessage(), "\n";
                }
            }
            $held = $send('no stream');
            $held->detach();
            try {
                $held->getStream();
            } catch (\LogicException $e) {
                echo 'first getStream: ', $e->getMessage();
            }
            break;

        case 'race':
            $held->detach();
            $tasks = $refused = [];
            for ($i = 0; $i < 200; ++$i) {
                $tasks[] = $send((string) $i, 0.02 + $i / 10_000);
            }
            usleep(10_000);
            foreach ($tasks as $i => $task) {
                usleep(100);
                try {
                    $task->detach();
                } catch (\RuntimeException) {
                    $refused[] = (string) $i;
                }
            }
            echo json_encode($refused);
            break;
    }
} catch (\Throwable $e) {
    echo get_class($e), ': ', $e->getMessage();
}
