# Self-host: a VM with systemd

1. **workerkit**. With Go 1.26+:
   ```
   go install github.com/dply-io/workerkit/cmd/workerkit@latest
   sudo install -m 755 "$(go env GOPATH)/bin/workerkit" /usr/local/bin/workerkit
   ```
   Or, from a release directory or URL you host holding `checksums.txt` and the tarballs that `make dist VERSION=x` builds, `WORKERKIT_BASE=<url or dir> sh install.sh` (installs to `~/.local/bin`, verifies the sha256). There is no public release feed yet.
2. **workerd** (glibc, Apache-2.0): `npm pack @cloudflare/workerd-linux-64` (or `-arm64`), `tar xzf`, then install `package/bin/workerd` to `/usr/local/bin/workerd`.
3. **User and apps**:
   ```
   sudo useradd --system --home /var/lib/workerkit --shell /usr/sbin/nologin workerkit
   sudo mkdir -p /srv/workerkit/apps && sudo cp -r examples/actors-chat /srv/workerkit/apps/actors-chat
   ```
   `TARGET` in the unit is `/srv/workerkit/apps`: a folder of app directories, one per subdirectory (for example `/srv/workerkit/apps/actors-chat`).
4. **Unit**: `sudo cp selfhost/workerkit.service /etc/systemd/system/ && sudo systemctl daemon-reload && sudo systemctl enable --now workerkit`.
5. Check: `node selfhost/check.mjs` from a machine with the repo, or `curl -H 'Host: actors-chat.localhost' http://127.0.0.1:8787/`.

State is `/var/lib/workerkit` (`StateDirectory=`), listening on `127.0.0.1:8787`: put nginx/Caddy in front for TLS and rewrite `Host` as described in [the overview](self-host.md#ports). `journalctl -u workerkit -f` has the host log; `sudo -u workerkit WORKERKIT_STATE=/var/lib/workerkit workerkit status` talks to the admin socket.

Stopping the unit sends `SIGTERM`; see [shutdown and durability](self-host.md#shutdown-and-durability).
