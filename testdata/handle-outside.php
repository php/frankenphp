<?php

try {
    \FrankenPHP\BackgroundWorker::current();
    echo 'no exception';
} catch (\LogicException $e) {
    echo $e->getMessage();
}
