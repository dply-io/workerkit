<?php
// Mirrors examples/ai-chat: text generation (serve.sh answers from a stand-in OpenAI server).
require __DIR__.'/_client.php';

$ai = $b->ai('AI');
show('chat', $ai->run('@cf/meta/llama-3.1-8b-instruct', ['messages' => [['role' => 'user', 'content' => 'hi from php']], 'max_tokens' => 64]));
show('embed', count($ai->run('@cf/baai/bge-base-en-v1.5', ['text' => ['abc']])['data'][0] ?? []) > 0);
