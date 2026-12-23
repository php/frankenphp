<?php

// Publishes an enum in its namespace, the case BG_ENUM names when set, then
// republishes it every 10ms, freeing the previous snapshot each time, unless
// BG_ENUM_ONCE is set.
require __DIR__.'/../enum-suit.php';
$worker = \FrankenPHP\BackgroundWorker::current();
$namespace = $worker->getNamespaces()['vars'][0];
$suit = constant($_SERVER['BG_ENUM'] ?? 'EnumSuit::Hearts');
$publications = 0;
$worker->setVars($namespace, ['suit' => $suit, 'n' => ++$publications]);
$worker->ready();
while ($worker->wait(isset($_SERVER['BG_ENUM_ONCE']) ? null : 0.01)) {
    $worker->setVars($namespace, ['suit' => $suit, 'n' => ++$publications]);
}
