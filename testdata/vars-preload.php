<?php

// Preload script: no worker runs yet, so no namespace resolves and the call
// throws. The outcome goes to a file next to the copy of this script the test
// makes, as nothing serves it.
try {
    $result = json_encode(FrankenPHP\get_vars('publisher'));
} catch (\Throwable $e) {
    $result = get_class($e).': '.$e->getMessage();
}
file_put_contents(__DIR__.'/result', $result);
