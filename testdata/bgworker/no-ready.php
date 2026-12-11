<?php

// Broken background worker: takes its BackgroundWorker but returns without
// calling ready(). Taking it is not the ready point, so this counts as a boot
// failure like early-return.php.
set_time_limit(0);
$worker = \FrankenPHP\BackgroundWorker::current();
