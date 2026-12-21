<?php

while (frankenphp_handle_request(static function () {
    echo memory_get_usage();
})) {
}
