<?php

// Pool bg worker reporting its place in the pool: each thread writes
// "index/size" to a file named after its index under BG_SENTINEL_DIR, then
// waits until the drain.
set_time_limit(0);
$handle = new \FrankenPHP\WorkerHandle();
$index = $handle->getPoolIndex();
file_put_contents($_SERVER['BG_SENTINEL_DIR'] . DIRECTORY_SEPARATOR . $index, $index . '/' . $handle->getPoolSize());
while ($handle->tick(null)) {
}
