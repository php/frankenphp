<?php

define('SID', 'site-A');

while (frankenphp_handle_request(static function () {
    if (isset($_GET['start'])) {
        session_start();
    }

    echo constant('SID');
})) {
}
