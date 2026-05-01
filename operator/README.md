# EdgeCore Operator

Phase 1 implementation of the EdgeCore control plane.

```
AgentDeployment CRD
        |
        v
+-------------------------+
| EdgeCore Operator       |
| - validates contract    |
| - renders Deployment    |
| - injects platform env  |
| - sets RuntimeClass     |
+-------------------------+
        |
        v
Kubernetes Deployment -> Pod runtimeClassName: kata-fc
```

## Commands

```bash
make test
make build
make run
```

## First Principles Boundary

The operator only understands the EdgeCore container contract: image, runtime,
resources, health probes, environment, and policy references. It must not import
agent framework SDKs. Frameworks remain inside agent images.
