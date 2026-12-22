# redis-rs-operator

A Kubernetes operator, written in Go with [kubebuilder](https://book.kubebuilder.io/), that runs
[redis-rs](https://github.com/Numeez/redis-rs) (a Redis-like database written in Rust) from a single custom resource.

You write this:

```yaml
apiVersion: cache.numeez.dev/v1alpha1
kind: RedisRS
metadata:
  name: redisrs-sample
spec:
  storage: 2Gi
```

and the operator creates and maintains everything needed to run it:

```
$ kubectl get rrs
NAME             READY   ENDPOINT              AGE
redisrs-sample   1       redisrs-sample:6969   5s
```

## What it manages

For each `RedisRS`, the reconcile loop ensures these objects exist and match the spec:

| Object | Name | Purpose |
|---|---|---|
| StatefulSet | `<name>` | One redis-rs pod with a stable identity (`<name>-0`) |
| PersistentVolumeClaim | `data-<name>-0` | Snapshot storage, created from `volumeClaimTemplates` and sized by `spec.storage` |
| Service | `<name>` | Stable address for clients and Prometheus (ports `redis` 6969, `metrics` 9001) |
| Headless Service | `<name>-headless` | Per-pod DNS (`<name>-0.<name>-headless`) |

```mermaid
flowchart LR
    CR[RedisRS] -->|reconcile| STS[StatefulSet]
    CR -->|reconcile| SVC[Service]
    CR -->|reconcile| HSVC[Headless Service]
    STS --> POD[Pod name-0]
    STS --> PVC[PVC data-name-0]
```

The pod runs with readiness and liveness probes on `GET /healthz`, CPU and memory requests, and a memory limit.

## How it works

- **Reconcile loop.** Each object is created or updated with `controllerutil.CreateOrUpdate`. Fields that
  Kubernetes treats as immutable (a Service's `clusterIP`, a StatefulSet's selector, `serviceName` and
  `volumeClaimTemplates`) are set only on creation; on update, only the replicas and pod template change.
- **Ownership.** Every object gets an owner reference to its `RedisRS`. Deleting the `RedisRS` removes them
  through Kubernetes garbage collection. The PVC is kept, so data survives.
- **Self-healing.** The controller watches the objects it owns (`Owns(...)`), so a Service deleted by hand is
  recreated within seconds.
- **Status.** `status.readyReplicas` and `status.endpoint` are written through the status subresource, only
  when they change. Print columns show them in `kubectl get rrs`.
- **Defaults and validation.** `spec.image` defaults to `redis-rs:slim` and `spec.storage` to `1Gi`, both
  applied by the API server from the CRD schema.
- **Least privilege.** RBAC markers grant exactly what the controller uses: `RedisRS` (plus status),
  StatefulSets and Services.

## Spec

| Field | Type | Default | Description |
|---|---|---|---|
| `image` | string | `redis-rs:slim` | Container image for redis-rs |
| `storage` | quantity | `1Gi` | Size of the persistent volume for snapshots |

## Running on kind

Prerequisites: Go 1.26+, Docker, kubectl, [kind](https://kind.sigs.k8s.io/).

```sh
kind create cluster --name redis-rs

# The redis-rs image the operator will run (built from the redis-rs repo)
kind load docker-image redis-rs:slim --name redis-rs

# Build the operator image and load it into kind
make docker-build IMG=redis-rs-operator:dev
kind load docker-image redis-rs-operator:dev --name redis-rs

# Install the CRD and deploy the operator
make deploy IMG=redis-rs-operator:dev
kubectl get pods -n redis-rs-operator-system

# Create a RedisRS
kubectl apply -f config/samples/cache_v1alpha1_redisrs.yaml
kubectl get rrs,sts,svc,pvc,pods
```

Use a tag other than `:latest` for local images: Kubernetes always tries to pull `:latest` from a registry.

To run the operator on your machine instead (it uses your kubeconfig):

```sh
make install
make run
```

### Clean up

```sh
kubectl delete -f config/samples/cache_v1alpha1_redisrs.yaml
make undeploy
```

## Testing

```sh
make test
```

The tests use [envtest](https://book.kubebuilder.io/reference/envtest.html), which runs a real API server and
etcd without the other controllers. They create a `RedisRS` with no spec, run one reconcile, and check that:

- the StatefulSet has the headless Service name, 1 replica, the default image and a `1Gi` volume claim
- the headless Service has `clusterIP: None`
- the Service exposes the `redis` and `metrics` ports
- the StatefulSet is controlled by the `RedisRS`
- `status.endpoint` is set

CI runs the tests and golangci-lint on every push.

## Lessons from building it

- **`omitzero`, not `omitempty`, for `resource.Quantity`.** A struct is never omitted by `omitempty`, so an unset
  storage field was sent as `"0"`, the CRD default never applied, and the API server rejected the StatefulSet.
  The envtest suite caught it.
- **RBAC markers must be their own comment block.** Without a blank line before the `Reconcile` doc comment,
  controller-gen skipped them. It went unnoticed with `make run` (admin credentials) and failed with
  `forbidden` once the operator ran in the cluster as a ServiceAccount.
- **Kinds ending in "s" pluralize differently** across tools (`redisrs` vs `redisrses`). The
  `+kubebuilder:resource:path=redisrs` marker sets the plural explicitly.

## Limitations

- One replica per `RedisRS`; redis-rs has no replication yet.
- No backups or upgrade checks: changing `spec.image` rolls the pod directly.
- `spec.storage` is fixed after creation, because `volumeClaimTemplates` is immutable.

## License

Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.