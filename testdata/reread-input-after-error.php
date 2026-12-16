<?php

try {
    file_get_contents('php://input');
} catch (FrankenPHP\RequestBodyException) {
    file_put_contents($_GET['marker'], strlen(file_get_contents('php://input')));
}
