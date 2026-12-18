<?php

// Dedicated worker fixture that never touches $_REQUEST so superglobal release
// tests isolate GC root tracking and synchronous GC re-entry without an
// unrelated $_REQUEST release forcing a rescan.

final class GcCycleNode
{
    /** @var list<string> */
    public static array $collected = [];

    public mixed $ref = null;

    public function __construct(public string $value, public bool $restoreSession = false)
    {
    }

    public function __destruct()
    {
        self::$collected[] = $this->value;
        if ($this->restoreSession) {
            $_SESSION = ['tenant' => $this->value];
        }
    }
}

$runsAtSetupEnd = 0;

while (frankenphp_handle_request(static function () use (&$runsAtSetupEnd): void {
    $uri = $_SERVER['PATH_INFO'] ?? '';

    if ($uri === '/cycle') {
        GcCycleNode::$collected = [];
        $node = new GcCycleNode('hank');
        // Make the array itself part of the cycle, then flush live buffered
        // roots before returning so ONLY frankenphp_release_super_globals()'s
        // zval_ptr_dtor() can buffer the now-unreachable cycle.
        $arr = ['node' => $node];
        $node->ref = &$arr;
        $_POST = $arr;
        unset($node, $arr);
        gc_collect_cycles();
        echo 'setup_roots=', gc_status()['roots'], "\n";
        return;
    }

    if ($uri === '/collect') {
        gc_collect_cycles();
        echo 'collected=', implode(',', GcCycleNode::$collected), "\n";
        return;
    }

    if ($uri === '/gc-reentry') {
        GcCycleNode::$collected = [];
        gc_collect_cycles();
        $before = gc_status();
        $threshold = (int) ($before['threshold'] ?? 10001);

        // One unreachable cycle whose destructor restores $_SESSION.
        $trigger = new GcCycleNode('iris', true);
        $trigger->ref = $trigger;
        unset($trigger);

        // Fill root buffer to threshold - 1 so releasing $_SERVER (which has
        // refcount=2 via EG(symbol_table) + PG(http_globals)) performs a
        // nonfinal decrement that hits the threshold and runs cycle GC
        // synchronously inside frankenphp_release_super_globals().
        while ((int) gc_status()['roots'] < $threshold - 1) {
            $tmp = new stdClass();
            $tmp->self = $tmp;
            unset($tmp);
        }

        $after = gc_status();
        $runsAtSetupEnd = (int) $after['runs'];
        echo 'setup_runs_delta=', $runsAtSetupEnd - (int) $before['runs'],
            ' roots=', (int) $after['roots'],
            ' threshold=', $threshold, "\n";
        return;
    }

    if ($uri === '/verify-reentry') {
        // Check BEFORE calling gc_collect_cycles() that GC already ran during
        // superglobal cleanup and that cleanup rescanned and cleared $_SESSION.
        $nowRuns = (int) gc_status()['runs'];
        echo 'cleanup_ran_gc=', $nowRuns > $runsAtSetupEnd ? 'yes' : 'no',
            ' collected=', implode(',', GcCycleNode::$collected),
            ' session=', isset($_SESSION) ? 'set' : 'unset', "\n";
        return;
    }

    echo "ok\n";
})) {
}
