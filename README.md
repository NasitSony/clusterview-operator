# ClusterView

A Kubernetes operator that watches a cluster and serves a live view of its nodes and pod
distribution — as a CRD status, an HTTP API, and a small embedded web UI.

![ClusterView UI](docs/screenshot.png)

---

## What it does

A `ClusterView` custom resource describes what to observe. The controller watches `Node` and
`Pod` objects, aggregates them, and writes a summary into the resource's status:

```
$ kubectl get clusterviews
NAME                 NODES   READY   PODS   OBSERVED
clusterview-sample   3       3       19     42s
```

The same operator serves an HTTP API and a browser UI showing node status, CPU and memory
capacity against allocatable, pod counts per node, and — on clicking a node — the pods running
on it, with phase and restart counts. The page refreshes every five seconds.

---

## Architecture

```
            ┌──────────────────────────────────────────────┐
            │              manager (one process)           │
            │                                              │
  Nodes ───▶│  informer cache ──▶ controller ──▶ CR status  │
  Pods  ───▶│         │                                     │
            │         └────────▶ HTTP server ──▶ API + UI   │
            └──────────────────────────────────────────────┘
                        ▲                          ▲
                   watch events              browser / curl
```

Both the controller and the HTTP server read from the **same informer cache** and compute their
view with the **same function** (`internal/aggregate.ClusterState`), so the CR status and the API
cannot disagree with each other.

| Path | What lives there |
|---|---|
| `api/v1alpha1/` | `ClusterView` types — spec, status, node summaries |
| `internal/controller/` | Reconciler, watches, status updates |
| `internal/aggregate/` | Pure aggregation function, shared by controller and API |
| `internal/web/` | HTTP API and the embedded frontend |
| `config/` | CRD, RBAC, manager deployment, samples |

---

## Local development

Requires Go 1.26+, kubectl, and access to a cluster.

```bash
export KUBECONFIG=/path/to/kubeconfig
kubectl config current-context          # check you're pointed where you think

make install                            # install the CRD
kubectl apply -f config/samples/view_v1alpha1_clusterview.yaml

make run                                # operator runs locally, against the cluster
```

Open **http://localhost:8082**.

To give it something to look at:

```bash
kubectl create deployment demo  --image=nginx --replicas=8
kubectl create deployment demo2 --image=redis --replicas=4
```

Run the tests:

```bash
go test ./...
```

---

## Deploying to a cluster

```bash
export IMG=ghcr.io/nasitsony/clusterview-operator:v0.1.0

# Build for the cluster's architecture, not your laptop's.
docker build --platform linux/amd64 -t $IMG .
docker push $IMG

make deploy IMG=$IMG

kubectl apply -f config/samples/view_v1alpha1_clusterview.yaml
kubectl apply -f config/samples/ui-service.yaml
```

`make deploy` installs the CRD, the RBAC (ClusterRole, ClusterRoleBinding, ServiceAccount) and
the manager Deployment into the `clusterview-operator-system` namespace.

Get the UI address:

```bash
kubectl -n clusterview-operator-system get svc clusterview-ui
# EXTERNAL-IP appears after a minute or two
```

Or without a load balancer:

```bash
kubectl -n clusterview-operator-system port-forward \
  deploy/clusterview-operator-controller-manager 8082:8082
```

Check it's healthy:

```bash
kubectl -n clusterview-operator-system get pods
kubectl -n clusterview-operator-system logs deploy/clusterview-operator-controller-manager
kubectl get clusterviews
```

Tear down with `make undeploy`.

---

## API

| Endpoint | Returns |
|---|---|
| `GET /api/state` | Cluster summary: node counts, pod counts by phase, per-node rollup with capacity and allocatable |
| `GET /api/nodes/{name}/pods` | Pods on that node — name, namespace, phase, restart count |
| `GET /` | The UI |

```bash
curl -s localhost:8082/api/state | jq '.nodeCount, [.nodes[] | {name, podCount}]'
```

---

## Design decisions

### Status holds the summary; the API serves the detail

A `ClusterView` lives in etcd and is subject to object size limits. Putting every pod into the
status would mean a cluster with a few thousand pods produces a custom resource large enough to
cause problems for the API server — an observability tool that degrades the thing it observes.

So the status carries counts and a per-node rollup, and per-pod detail is served by the HTTP API
reading from the cache. The status answers *how is the cluster*; the API answers *what exactly is
on this node*.

### One aggregation function, two consumers

`internal/aggregate.ClusterState` is a pure function over a `NodeList` and a `PodList`. The
controller writes its output to status; the HTTP handler serves it directly. Neither can drift
from the other, because there is only one implementation.

It also makes the interesting logic testable without a cluster — see
`internal/aggregate/aggregate_test.go`, which covers phase counting, per-node attribution,
unscheduled pods, and ordering.

### Reads come from the informer cache, not the API server

controller-runtime's default client reads from a cache backed by informers. Every `List` in the
reconciler and in the HTTP handlers is served from memory, so reconciling — or refreshing the UI
every five seconds — puts no load on the API server. The watches that populate that cache are the
same ones that trigger reconciliation.

### Status is only written when it changes

The controller watches Pods and Nodes, and it writes to a `ClusterView`. Writing status
unconditionally would be a feedback loop: a status write is itself an event, which triggers a
reconcile, which writes status.

`statusEqual` compares the newly computed status against the current one — ignoring the
`observedAt` timestamp, which changes every time by definition — and returns early if nothing
material has changed.

This is also why node ordering is deterministic. Go map iteration is randomised, so without the
sort in `ClusterState` the node list would come out in a different order on every reconcile,
every comparison would report a difference, and the guard would never fire.

### Watch-driven *and* periodically refreshed

Watches handle everything that generates an event: pods scheduled, nodes going NotReady,
deployments scaling. `RequeueAfter: spec.refreshInterval` covers what doesn't — notably
capacity and allocatable values, which change without a corresponding watch event the controller
is subscribed to, and recovery if a watch is ever missed.

`refreshInterval` is configurable per `ClusterView` and defaults to 30s.

### A field index for the per-node pod query

`GET /api/nodes/{name}/pods` filters pods by `spec.nodeName`, which is not something the cache
can answer without help. The manager registers a field index for it at startup, which lets the
query be an indexed lookup rather than a full scan of every pod in the cluster.

### Least privilege

The operator reads nodes and pods and writes only its own resource:

```yaml
- apiGroups: [""]
  resources: [nodes, pods]
  verbs: [get, list, watch]
```

No write verbs on any core resource. This was verified by deploying — running locally with an
admin kubeconfig proves nothing about whether the ServiceAccount's permissions are sufficient.

### Leader election

The deployment runs with leader election enabled. Only one replica reconciles at a time, which
matters because the status write is a read-modify-write: two controllers computing and writing
concurrently would produce conflicts, wasted updates, and — if one held a stale view — a status
that flaps between two versions of the truth.

The alternative is to make concurrent writers safe rather than preventing them, which means
optimistic concurrency and conflict retry on every update. Leader election is the cheaper answer
when one writer is fast enough, and at this scale it is.

### The HTTP server is a manager Runnable

Rather than starting a server in `main` alongside the manager, `web.Server` implements
`manager.Runnable` and is registered with `mgr.Add`. The manager then owns its lifecycle — it
starts after the cache has synced and shuts down gracefully with everything else on the same
context.

---

## Limitations, and what I would change

**Aggregation recomputes everything on every reconcile.** `ClusterState` walks all nodes and all
pods. At three nodes and nineteen pods that is free; at a thousand nodes and fifty thousand pods
it is not. The fix is incremental aggregation — update counts from the event rather than
recomputing from scratch — at the cost of a more complex and more easily corrupted code path.

**Status size grows with node count.** The per-node rollup is bounded by nodes rather than pods,
which is a far slower growth curve, but it is still unbounded. At several thousand nodes I would
drop the per-node array from status entirely and keep only the totals, leaving per-node data to
the API.

**Every node or pod event enqueues every ClusterView.** The watch mapper lists all `ClusterView`
resources and enqueues each. With one or two of them this is right; with many, it would be worth
indexing by namespace selector so an event only wakes the resources that care about it.

**The UI has no authentication.** Exposed via a LoadBalancer it is open to anyone who finds the
address. For anything beyond a demo this belongs behind an ingress with auth, or kept as a
ClusterIP service reached by port-forward.

**No pagination.** `GET /api/nodes/{name}/pods` returns everything on the node. Fine for
hundreds, not for a node packed with thousands.

**Only `envtest`-free tests.** The aggregation is unit tested; the reconciler is not. The next
thing I would add is an envtest suite covering the status-change guard specifically, since that
is the piece whose failure mode is a silent hot loop rather than a visible error.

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
