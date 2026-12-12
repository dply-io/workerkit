<?php
// Mirrors examples/d1-users: a users table. Needs sqld behind the engine (D1_SQLD_URL), see serve.sh.
require __DIR__.'/_client.php';

$db = $b->d1('DB');
$db->exec('create table if not exists users (id integer primary key, name text not null)');
$meta = $db->run('insert into users (name) values (?)', ['ann']);
show('inserted id', $meta['last_row_id'] ?? null);
$db->batch([['insert into users (name) values (?)', ['bob']], ['insert into users (name) values (?)', ['cy']]]);
show('rows', $db->query('select * from users order by id'));
show('first', $db->first('select name from users where name = ?', ['bob']));
show('raw', $db->raw('select id, name from users order by id limit 2'));
$db->exec('drop table users');
