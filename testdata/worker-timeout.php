<?php

while (frankenphp_handle_request(function () {
    if (isset($_GET['timeout'])) {
        set_time_limit(1);
        while (true) {
        }
    }

    echo 'ok';
})) {
}
