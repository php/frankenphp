<?php

define('SID', 'site-A');

while (frankenphp_handle_request(static function () {
    if (isset($_GET['start'])) {
        @ini_set('session.use_only_cookies', '0');
        session_start();
    }

    echo constant('SID');
})) {
}
