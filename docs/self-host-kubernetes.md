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
