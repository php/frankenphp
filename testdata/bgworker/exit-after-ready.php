<?php

// Reaches the ready point, then returns at once: a clean
// exit past it is re-run, paced like a crash so it does not spin. Runs are
// counted in BG_COUNT_FILE.
file_put_contents($_SERVER['BG_COUNT_FILE'], "run\n", FILE_APPEND);
\FrankenPHP\BackgroundWorker::current()->ready();
