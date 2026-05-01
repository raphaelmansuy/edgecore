# Task Log: Doc 15 — Local Developer Experience

## Actions
- Created `docs/15-local-dev/01-local-dev.md` (1280 lines, 17 sections)
- Added row 15 to `docs/README.md`
- Added Local Development cross-ref to docs 03 (architecture), 05 (compute plane), 10 (roadmap)

## Decisions
- Three-tier model: container-only (T1) → K3S/OrbStack (T2) → full Kata+Istio (T3)
- Kata+Firecracker excluded from OrbStack/T2 (no nested KVM in OrbStack VMs)
- Dex OIDC stub replaces Keycloak in T2; edgecore-tts-mock replaces real TTS
- OrbStack `*.k8s.orb.local` wildcard domain used; K3S uses `*.k8s.local` on Linux
- Tilt for hot-reload (<5s code change to running agent)
- Dev tokens have `edgecore_dev: true` claim to prevent production misuse
- Jaeger replaces Grafana Tempo in T2; Prometheus replaces Mimir

## Next Steps
- Implement `edgecore dev` CLI (Phase 1 roadmap item)
- Create `Tiltfile` template in repo root
- Create `helm/charts/edgecore/values-dev.yaml` scaffold

## Lessons
- OrbStack K3S Istio needs `--set values.cni.cniBinDir=/var/lib/rancher/k3s/data/current/bin` flag
- K3D is preferable to K3S for CI because of fast `k3d cluster delete` reset cycle
