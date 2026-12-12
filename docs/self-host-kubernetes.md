# Self-host: Kubernetes

`selfhost/k8s/` is a kustomization with a Service and a **single-replica StatefulSet** whose PVC (`5Gi`, ReadWriteOnce) holds the state at `/data`. It runs as uid 10001 with `fsGroup` set so the volume is writable.

```
docker build -f selfhost/Dockerfile -t REGISTRY/workerkit:0.1 .   # APP_DIR bakes your app in, see the Docker page
docker push REGISTRY/workerkit:0.1
# edit images: in selfhost/k8s/kustomization.yaml to REGISTRY/workerkit, tag 0.1
kubectl kustomize selfhost/k8s            # render and read it
kubectl apply -k selfhost/k8s             # when you are sure which cluster you are on
kubectl port-forward svc/workerkit 8787:8787
node selfhost/check.mjs                   # with the port-forward running
```

Notes:

- Keep `replicas: 1`. Durable Object storage is local disk; two pods with two volumes would be two separate worlds.
- The app is in the image (`/apps`); the PVC holds only state. Roll out a new app version by pushing a new image tag: the pod restarts, the PVC stays.
- `terminationGracePeriodSeconds: 30` covers the stop sequence in [shutdown and durability](self-host.md#shutdown-and-durability).
- For an Ingress, send traffic to port 8787 and rewrite `Host` to `<app name>.localhost` (nginx: `nginx.ingress.kubernetes.io/upstream-vhost: my-app.localhost`). WebSockets must be allowed.
- Add `storageClassName` to the claim if your cluster has no default.

## What the manifests contain

`selfhost/k8s/workerkit.yaml` has two objects:

- a **Service** named `workerkit` on port 8787, selecting pods labelled `app: workerkit`,
- a **StatefulSet** with one replica. Its container runs `workerkit serve /apps --listen 0.0.0.0:8787`, has a TCP readiness probe on 8787, and mounts the claim `data` at `/data`. The claim is created from `volumeClaimTemplates` (`ReadWriteOnce`, `5Gi`).

`kustomization.yaml` points at it and has the one thing you edit: the image `name`, `newName` and `newTag`.

## Steps

1. Build the image with your app baked in. See [self-host-docker.md](self-host-docker.md) for `APP_DIR` and for layering an app over the base image.
2. Push it to a registry the cluster can pull from.
3. Edit `images:` in `selfhost/k8s/kustomization.yaml` to your repository and tag.
4. Read the result first: `kubectl kustomize selfhost/k8s`.
5. Apply it: `kubectl apply -k selfhost/k8s`. Check the context you are on before you do.
6. Check it from your machine: `kubectl port-forward svc/workerkit 8787:8787`, then `node selfhost/check.mjs`. The check says one message to an actor and prints the history.

## Why one replica

Durable Object and actor state is a SQLite file on the pod's disk. Two pods would each have their own volume, so each would be a separate world with its own copy of every object. Keep `replicas: 1`. A restart is short: the pod stops with a 30 second grace period for the shutdown sequence in [self-host.md](self-host.md#shutdown-and-durability), and the new pod mounts the same volume.

## Update the app

The app lives in the image and the volume holds only state. Push a new tag, change `newTag`, apply again. The pod restarts and the volume stays, so actors keep their data.

## Ingress

Send traffic to port 8787. workerkit picks the worker from the `Host` header, so rewrite it to `<app name>.localhost`. With ingress-nginx:

```yaml
metadata:
  annotations:
    nginx.ingress.kubernetes.io/upstream-vhost: my-app.localhost
```

WebSockets must be allowed through the ingress, or actors that use `connect` fail with a refused upgrade.

## Storage and backups

The claim uses your cluster's default storage class. Add `storageClassName` to the claim if there is none. Everything is under `/data`, so a volume snapshot is a complete backup. Take it while the pod runs only if your storage supports consistent snapshots; otherwise scale the StatefulSet to 0 first.

## Security

The pod runs as uid 10001 with `fsGroup` set so the volume is writable. The Service is a ClusterIP, so port 8787 is reachable only inside the cluster until you add an Ingress. Decide on authentication at the ingress.
