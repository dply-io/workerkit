<?php
// Mirrors examples/send-email: send a message. Needs SMTP_URL on the engine; locally Paddock's mail catcher.
require __DIR__.'/_client.php';

show('sent', $b->email('EMAIL')->send(['from' => 'hello@example.com', 'to' => 'you@example.com', 'subject' => 'From PHP', 'text' => 'Sent through the bridge.']));
