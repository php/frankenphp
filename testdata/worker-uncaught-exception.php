<?php

while (frankenphp_handle_request(static function (): void {
    throw new Exception('uncaught');
})) {
}
