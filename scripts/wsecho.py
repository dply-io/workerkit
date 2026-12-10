#!/usr/bin/env python3
"""Tiny WebSocket client (stdlib): connect to host:port/path with X-Worker, send each argument as a text frame, print the replies."""
import base64, os, socket, struct, sys

host, port, path, worker, *msgs = sys.argv[1:]
s = socket.create_connection((host, int(port)), timeout=5)
key = base64.b64encode(os.urandom(16)).decode()
s.sendall(f"GET {path} HTTP/1.1\r\nHost: {host}\r\nX-Worker: {worker}\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: {key}\r\nSec-WebSocket-Version: 13\r\n\r\n".encode())
buf = b""
while b"\r\n\r\n" not in buf:
    buf += s.recv(4096)
head, _, rest = buf.partition(b"\r\n\r\n")
print(head.split(b"\r\n")[0].decode())

def read(n):
    global rest
    while len(rest) < n:
        rest += s.recv(4096)
    out, rest = rest[:n], rest[n:]
    return out

for m in msgs:
    data = m.encode()
    mask = os.urandom(4)
    s.sendall(bytes([0x81, 0x80 | len(data)]) + mask + bytes(b ^ mask[i % 4] for i, b in enumerate(data)))
    b1, b2 = read(2)
    n = b2 & 0x7F
    print(read(n).decode())
s.close()
