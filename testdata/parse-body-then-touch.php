<?php

try {
    request_parse_body();
    touch($_GET['marker']);
} catch (FrankenPHP\RequestBodyException $e) {
    touch($_GET['marker'] . ($e->getPrevious() ? '-chained' : '-caught'));
}
