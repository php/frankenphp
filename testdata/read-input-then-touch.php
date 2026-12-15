<?php

try {
    file_get_contents('php://input');
    touch($_GET['marker']);
} catch (FrankenPHP\RequestBodyTooLargeException|FrankenPHP\RequestBodyTimeoutException) {
    touch($_GET['marker'] . '-caught');
}
