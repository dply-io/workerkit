<?php
// Mirrors examples/r2-files: upload (a string, then a file streamed from disk), head, list, download, delete.
require __DIR__.'/_client.php';

$files = $b->r2('FILES');
$files->put('demo/hello.txt', 'hello world', contentType: 'text/plain', metadata: ['by' => 'php']);
$tmp = tempnam(sys_get_temp_dir(), 'r2'); file_put_contents($tmp, str_repeat('0123456789', 100000)); // 1 MB
$fh = fopen($tmp, 'r'); $files->put('demo/big.bin', $fh); fclose($fh);
show('head', $files->head('demo/hello.txt'));
show('list demo/', array_column($files->list(prefix: 'demo/')['objects'], 'size', 'key'));
show('get', $files->get('demo/hello.txt'));
$out = fopen($tmp.'.out', 'w'); $files->get('demo/big.bin', $out); fclose($out); // streamed to disk
show('big round trip', filesize($tmp.'.out') === 1000000 && md5_file($tmp) === md5_file($tmp.'.out'));
$files->delete('demo/hello.txt'); $files->delete('demo/big.bin');
show('after delete', $files->get('demo/hello.txt'));
unlink($tmp); unlink($tmp.'.out');
