<?php
// Mirrors examples/d1-users: a users table. Needs sqld behind the engine (D1_SQLD_URL), see serve.sh.
require __DIR__.'/_client.php';

$db = $b->d1('DB');
$t = 'users_'.bin2hex(random_bytes(4)); // this run's own table, so two runs at once don't collide
$db->exec("create table $t (id integer primary key, name text not null)");
$meta = $db->run("insert into $t (name) values (?)", ['ann']);
show('inserted id', $meta['last_row_id'] ?? null);
$db->batch([["insert into $t (name) values (?)", ['bob']], ["insert into $t (name) values (?)", ['cy']]]);
show('rows', $db->query("select * from $t order by id"));
show('first', $db->first("select name from $t where name = ?", ['bob']));
show('raw', $db->raw("select id, name from $t order by id limit 2"));
$db->exec("drop table $t");
