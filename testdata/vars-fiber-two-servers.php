<?php

// HTTP worker of any server. Its first request starts a fiber reading "cfg",
// which the autoloader of the enum suspends in the middle of the copy; the next
// request resumes it, then each reads "cfg" itself. The response tells what the
// fiber read, then what the request read.
spl_autoload_register(static function (): void {
    if (Fiber::getCurrent()) {
        Fiber::suspend();
    }
    require_once __DIR__.'/enum-suit.php';
});
$read = static fn (): string => FrankenPHP\get_vars('cfg')['suit']->name;
$fiber = new Fiber($read);
$handler = static function () use ($fiber, $read): void {
    if (!$fiber->isStarted()) {
        $fiber->start();
        echo 'suspended';

        return;
    }
    if ($fiber->isSuspended()) {
        $fiber->resume();
    }
    echo $fiber->getReturn(), ' ', $read();
};

while (frankenphp_handle_request($handler)) {
}
