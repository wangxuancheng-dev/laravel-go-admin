# Kubernetes examples

Minimal manifests for Laravel Go Admin. **Not** a Helm chart — copy and adapt.

| File | Purpose |
|------|---------|
| `secret.example.yaml` | Rename to `secret.yaml` and fill values (do not commit real secrets) |
| `web.yaml` | Deployment + Service for HTTP, with the SSR server beside the app |
| `queue.yaml` | Queue worker Deployment |
| `scheduler.yaml` | Single-replica `schedule:work` |
| `ingress.example.yaml` | Optional Ingress sketch |

Assumes you already have Postgres, Redis, and an Ingress controller. Build/push the image from the repo root `Dockerfile` first, and the SSR image with `docker build --target ssr`.
