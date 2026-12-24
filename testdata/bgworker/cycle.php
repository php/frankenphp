<?php

// Works for 150ms, then returns: a worker that processes a batch and lets
// FrankenPHP re-run it, which must not be throttled. Records when each run
// started, on a clock that never jumps, so a test can see whether the
// interval between them grows.
file_put_contents($_SERVER['BG_COUNT_FILE'], hrtime(true) / 1e9 . "\n", FILE_APPEND);
\FrankenPHP\BackgroundWorker::current()->ready();
usleep(150000);
