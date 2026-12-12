<?php
// Mirrors examples/analytics-hits: record a data point (write-only; query it through the engine's SQL route).
require __DIR__.'/_client.php';

$b->analytics('HITS')->write(indexes: ['home'], blobs: ['php', 'ad'], doubles: [1, 12.5]);
show('written', true);
