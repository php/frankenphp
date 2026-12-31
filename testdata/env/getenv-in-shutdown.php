<?php

final class Reporter implements SessionHandlerInterface, SessionIdInterface, SessionUpdateTimestampHandlerInterface
{
    public function __construct(private string $path) {}

    public function report(string $stage): void
    {
        file_put_contents($this->path, json_encode([$stage, getenv('FRANKENPHP_TEST_FROM_ENV'), getenv('FRANKENPHP_TEST_CHANGED'), getenv('FRANKENPHP_TEST_ADDED')])."\n", FILE_APPEND);
    }

    public function open(string $path, string $name): bool { return true; }

    public function close(): bool { return true; }

    public function read(string $id): string { return ''; }

    public function write(string $id, string $data): bool
    {
        $this->report('session');

        return true;
    }

    public function destroy(string $id): bool { return true; }

    public function gc(int $max_lifetime): int { return 0; }

    public function create_sid(): string { return bin2hex(random_bytes(16)); }

    public function validateId(string $id): bool { return true; }

    public function updateTimestamp(string $id, string $data): bool { return true; }
}

final class ReportOnDestruct
{
    public function __construct(private Reporter $reporter) {}

    public function __destruct()
    {
        $this->reporter->report('destructor');
    }
}

$reporter = new Reporter(getenv('FRANKENPHP_TEST_REPORT_PATH'));

if (isset($_SERVER['FRANKENPHP_WORKER'])) {
    while (frankenphp_handle_request(static function () { echo getenv('FRANKENPHP_TEST_FROM_ENV'); })) {
    }
}

if (getenv('FRANKENPHP_TEST_CHANGED') !== false) {
    putenv('FRANKENPHP_TEST_CHANGED=putenv');
    putenv('FRANKENPHP_TEST_ADDED=putenv');
}

$reporter->report('script');

register_shutdown_function(static function () use ($reporter) {
    $reporter->report('shutdown');

    match (getenv('FRANKENPHP_TEST_SHUTDOWN_END')) {
        'exit' => exit(1),
        'fatal' => eval('break;'),
        default => null,
    };
});

$onDestruct = new ReportOnDestruct($reporter);

// not registering a shutdown function leaves the session to be written by the extension's RSHUTDOWN
session_set_save_handler($reporter, false);
session_id('getenv-in-shutdown');
session_start();
$_SESSION['foo'] = 'bar';
