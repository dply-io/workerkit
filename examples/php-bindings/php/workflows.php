<?php
// Mirrors examples/workflow-demo: start a workflow, poll its status until it completes.
require __DIR__.'/_client.php';

$wf = $b->workflow('ORDER');
$id = $wf->create(['items' => [['price' => 5, 'qty' => 2], ['price' => 3, 'qty' => 1]]]);
show('created', $id);
for ($i = 0; $i < 30; $i++) {
    $s = $wf->status($id);
    if (in_array($s['status'], ['complete', 'errored', 'terminated'], true)) break;
    usleep(500000);
}
show('status', $s);
