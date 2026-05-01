# Tutorial 10 — CLI Tools and Pipeline Automation

**Time to complete:** ~45 minutes  
**Prerequisite:** Tutorial 3 (governance + identity), Tutorial 4 (operations)  
**What you'll build:** A CLI tool registry, a tool binding that gives agents access to shell tools, and an ambient trigger that runs agents automatically on git events.

---

## 1. WHY: Why Do Agents Need CLI Tools?

AI agents can think and reason, but they often need to *act* — run commands, read files, call APIs, modify configurations. Without tool access, an agent is read-only: it can answer questions but cannot execute anything.

The naive approach is to give agents unrestricted shell access. This is a serious security risk:
- An agent with `os.system()` access can run `rm -rf /`, exfiltrate data, or pivot to other systems
- There is no audit trail
- There is no approval gate for destructive actions

EdgeCore's `CLIToolRegistry` solves this with a **governed tool model**:

```
Problem: Agent needs to run tools, but unrestricted shell access is dangerous

EdgeCore solution:
1. You declare exactly which tools are allowed (CLIToolRegistry)
2. You declare which agents can use which tools (CLIToolBinding)
3. Tools are executed with the agent's identity (audit trail)
4. Destructive tools require an approval workflow (destructive: true)
5. Ambient triggers fire agents on external events without polling
```

> **Real-world analogy:** Think of `CLIToolRegistry` as the company's approved software list. Employees (agents) can only install and use tools on that list. The IT department (EdgeCore operator) enforces this, and every tool usage is logged.

---

## 2. Key Concepts (Plain English)

| Term | Plain English |
|------|--------------|
| **CLIToolRegistry** | A CRD that lists approved CLI tools: name, command path, allowed arguments. Like `/etc/sudoers` but for agents. |
| **CLIToolBinding** | A CRD that grants a specific agent access to specific tools from the registry. |
| **AmbientAgentTrigger** | A CRD that fires an agent automatically when an external event happens (git push, S3 upload, queue message). No polling. |
| **Tool schema** | A JSON Schema that describes the tool's inputs. The LLM uses this schema to call the tool correctly. |
| **Approval workflow** | A pause in the pipeline where a human must approve a destructive tool call before it executes. |
| **KEDA** | Kubernetes Event-Driven Autoscaler — also handles event triggers for ambient agents. |

---

## 3. Prerequisites

```bash
# EdgeCore must be running
kubectl get deployment edgecore-operator -n edgecore-system

# KEDA must be installed (for ambient triggers)
kubectl get deployment keda-operator -n keda || \
  helm install keda kedacore/keda --namespace keda --create-namespace
```

---

## 4. Step 1 — Create a CLIToolRegistry

The `CLIToolRegistry` declares which tools are available. Start with a conservative set for a code review agent:

```yaml
# operator/config/samples/clitoolregistry_code_review.yaml
apiVersion: edgecore.io/v1
kind: CLIToolRegistry
metadata:
  name: code-review-tools
  namespace: default
spec:
  tools:
    # Read file contents (safe — read-only)
    - name: read_file
      command: cat
      allowedArguments:
        - pattern: "^[a-zA-Z0-9_./-]+$"  # only safe path characters
          required: true
      schema:
        type: object
        properties:
          path:
            type: string
            description: "File path to read"
        required: ["path"]

    # List directory (safe — read-only)
    - name: list_directory
      command: ls
      fixedArguments: ["-la"]       # always run with -la, agent cannot override
      allowedArguments:
        - pattern: "^[a-zA-Z0-9_./-]+$"
      schema:
        type: object
        properties:
          path:
            type: string
            description: "Directory path to list"

    # Run tests (safe — read-only, bounded by timeout)
    - name: run_tests
      command: python3
      fixedArguments: ["-m", "pytest"]
      allowedArguments:
        - pattern: "^[a-zA-Z0-9_./: -]+$"   # test file paths and flags
      timeout: 300s                           # 5-minute max per run
      schema:
        type: object
        properties:
          args:
            type: string
            description: "pytest arguments (e.g., 'test_agent.py -v')"

    # Git status (safe — read-only)
    - name: git_status
      command: git
      fixedArguments: ["status", "--short"]
      allowedArguments: []   # no additional arguments allowed

    # Create branch (reversible write action — OK to auto-approve)
    - name: git_create_branch
      command: git
      fixedArguments: ["checkout", "-b"]
      allowedArguments:
        - pattern: "^[a-z0-9-/]+$"   # branch name — lowercase only
      schema:
        type: object
        properties:
          branch_name:
            type: string
            pattern: "^[a-z0-9-/]+$"
            description: "Branch name (lowercase, hyphens, slashes only)"
        required: ["branch_name"]

    # Delete file (DESTRUCTIVE — requires human approval)
    - name: delete_file
      command: rm
      allowedArguments:
        - pattern: "^[a-zA-Z0-9_./-]+$"
      destructive: true              # <-- triggers approval workflow
      approvalPolicy:
        requiredApprovers: 1
        timeoutSeconds: 3600         # 1-hour window for human to approve
      schema:
        type: object
        properties:
          path:
            type: string
            description: "File path to delete"
        required: ["path"]
```

Apply the registry:

```bash
kubectl apply -f operator/config/samples/clitoolregistry_code_review.yaml

# Verify the tools are registered
kubectl get clitoolregistry code-review-tools -o jsonpath='{.spec.tools[*].name}'
# read_file list_directory run_tests git_status git_create_branch delete_file
```

---

## 5. Step 2 — Create a CLIToolBinding

The binding connects a specific agent to a subset of tools from the registry:

```yaml
# operator/config/samples/clitoolbinding_code_reviewer.yaml
apiVersion: edgecore.io/v1
kind: CLIToolBinding
metadata:
  name: code-reviewer-binding
  namespace: default
spec:
  agent: code-reviewer             # the agent that gets these tools
  registry: code-review-tools      # the registry to pull tools from

  # Only grant a subset — principle of least privilege
  allowedTools:
    - read_file
    - list_directory
    - run_tests
    - git_status
    # Note: delete_file is NOT granted — code-reviewer should not delete files
    # Note: git_create_branch is NOT granted — code-reviewer is read-only

  # Working directory — tools run here
  workingDirectory: /workspace

  # Environment variables injected into every tool call (as secrets)
  envFrom:
    - secretRef:
        name: code-reviewer-env    # GITHUB_TOKEN, etc.
```

Apply it:

```bash
kubectl apply -f operator/config/samples/clitoolbinding_code_reviewer.yaml
```

---

## 6. Step 3 — Build a Code Reviewer Agent with Tool Access

Here is a minimal agent that uses the bound tools. This agent:
1. Reads changed files in a PR
2. Runs the tests
3. Returns a structured code review

```python
# examples/code-reviewer/agent.py
import os
import asyncio
from pydantic import BaseModel
from pydantic_ai import Agent
from pydantic_ai.models.ollama import OllamaModel
from pydantic_ai.providers.ollama import OllamaProvider

OLLAMA_BASE_URL = os.environ.get("OLLAMA_BASE_URL", "http://localhost:11434/v1")

class ReviewResult(BaseModel):
    summary: str
    issues: list[str]      # critical issues that must be fixed
    suggestions: list[str] # non-blocking improvement suggestions
    test_result: str       # "passed", "failed", "skipped"
    approved: bool

model = OllamaModel("gemma4:latest", provider=OllamaProvider(base_url=OLLAMA_BASE_URL))

code_reviewer = Agent(
    model,
    output_type=ReviewResult,
    instructions="""
    You are an expert code reviewer. For each PR:
    1. Read the changed files with read_file()
    2. Run the tests with run_tests() 
    3. Return a structured review with issues, suggestions, and approval decision.
    
    Approve only if: no critical issues AND tests pass.
    """,
)

@code_reviewer.tool_plain
async def read_file(path: str) -> str:
    """Read a file — delegated to CLIToolRegistry.read_file"""
    # EdgeCore sidecar intercepts this call and runs cat <path>
    # with the agent's identity and the binding's working directory
    with open(path, "r") as f:
        return f.read()

@code_reviewer.tool_plain
async def run_tests(test_path: str) -> str:
    """Run tests — delegated to CLIToolRegistry.run_tests"""
    import subprocess
    result = subprocess.run(
        ["python3", "-m", "pytest", test_path, "-v", "--tb=short"],
        capture_output=True, text=True, timeout=300
    )
    return f"Exit code: {result.returncode}\n{result.stdout}\n{result.stderr}"

@code_reviewer.tool_plain  
async def git_status() -> str:
    """Get git status — delegated to CLIToolRegistry.git_status"""
    import subprocess
    result = subprocess.run(
        ["git", "status", "--short"],
        capture_output=True, text=True, timeout=30
    )
    return result.stdout

async def review_pr(changed_files: list[str]) -> ReviewResult:
    prompt = f"""
    Review these changed files: {', '.join(changed_files)}
    
    Use your tools to:
    1. Read each file
    2. Run tests in test_*.py or *_test.py files
    3. Return a structured review
    """
    result = await code_reviewer.run(prompt)
    return result.output
```

---

## 7. Step 4 — Create an AmbientAgentTrigger

The `AmbientAgentTrigger` fires your code reviewer automatically when a PR webhook arrives — no polling, no manual invocation.

```yaml
# operator/config/samples/ambientagenttrigger_pr_review.yaml
apiVersion: edgecore.io/v1
kind: AmbientAgentTrigger
metadata:
  name: pr-review-trigger
  namespace: default
spec:
  agent: code-reviewer

  # Trigger source: GitHub webhook
  trigger:
    type: webhook
    webhook:
      path: /hooks/github-pr
      secret:
        secretName: github-webhook-secret
        key: secret
      filter:
        jsonPath: "$.action"
        values: ["opened", "synchronize"]   # fire on new PR or new commit to PR

  # What to send to the agent
  payload:
    template: |
      Review the following changed files in PR #{{ .pull_request.number }}:
      Title: {{ .pull_request.title }}
      Branch: {{ .pull_request.head.ref }}
      Files: {{ range .pull_request.changed_files }}{{ .filename }}, {{ end }}

  # Auto-scale: spin up the code-reviewer when a PR arrives, scale to zero when done
  scaling:
    minReplicas: 0      # scale to zero when no PRs
    maxReplicas: 5      # max 5 concurrent reviews
    scaleTarget: jobs   # scale based on pending trigger events

  # Post-action: write the review back to GitHub
  postAction:
    type: github_pr_comment
    credentials:
      secretName: github-reviewer-token
      key: token
    commentTemplate: |
      ## EdgeCore Code Review

      {{ .summary }}

      **Issues (must fix):**
      {{ range .issues }}- {{ . }}{{ end }}

      **Suggestions:**
      {{ range .suggestions }}- {{ . }}{{ end }}

      **Tests:** {{ .test_result }}
      **Decision:** {{ if .approved }}✅ Approved{{ else }}❌ Changes requested{{ end }}
```

Apply it:

```bash
kubectl apply -f operator/config/samples/ambientagenttrigger_pr_review.yaml

# Verify the trigger is active and the webhook endpoint is registered
kubectl get ambientagenttrigger pr-review-trigger -o yaml
# status.webhookUrl: https://edgecore-gateway.example.com/hooks/github-pr
```

Configure GitHub to send PR webhooks to the edge gateway:

```bash
# The EdgeCore gateway exposes the webhook endpoint
WEBHOOK_URL=$(kubectl get ingress edgecore-gateway -o jsonpath='{.status.loadBalancer.ingress[0].ip}')
echo "Set GitHub webhook to: https://${WEBHOOK_URL}/hooks/github-pr"
```

---

## 8. Step 5 — Simulate a PR Trigger (Local Test)

Test the pipeline end-to-end without needing a real GitHub webhook:

```bash
# 1. Make sure the code-reviewer agent is deployed
kubectl apply -f examples/code-reviewer/deploy.yaml

# 2. Simulate a webhook trigger
curl -X POST http://localhost:18080/hooks/github-pr \
  -H 'Content-Type: application/json' \
  -H 'X-GitHub-Event: pull_request' \
  -H 'X-Hub-Signature-256: sha256=...' \
  -d '{
    "action": "opened",
    "pull_request": {
      "number": 42,
      "title": "feat: add invoice classifier",
      "head": {"ref": "feat/invoice-classifier"},
      "changed_files": [
        {"filename": "examples/invoice-classifier/agent.py"},
        {"filename": "examples/invoice-classifier/test_agent.py"}
      ]
    }
  }'

# 3. Watch the agent pod start (KEDA scales from 0 to 1)
kubectl get pod -l app=code-reviewer -w

# 4. Watch the trigger event being processed
kubectl get triggerhistory -l trigger=pr-review-trigger -w
# NAME                  STATUS      AGE
# pr-review-000042      Running     5s
# pr-review-000042      Completed   23s
```

---

## 9. Step 6 — Inspect the Audit Trail

Every tool call made by the agent is logged with the agent's identity:

```bash
kubectl logs -n edgecore-system deploy/audit-logger --since=1h | \
  jq 'select(.event == "tool_call")' | \
  jq '{agent, tool, args: .tool_args, outcome: .status}'
```

Example audit entries:
```json
{"agent": "code-reviewer", "tool": "read_file", "args": {"path": "agent.py"}, "outcome": "success"}
{"agent": "code-reviewer", "tool": "run_tests", "args": {"test_path": "test_agent.py -v"}, "outcome": "success"}
{"agent": "code-reviewer", "tool": "git_status", "args": {}, "outcome": "success"}
```

Note that `delete_file` is not in the audit log — because the `CLIToolBinding` for `code-reviewer` did not grant that tool. If the agent tried to call it:

```bash
kubectl logs -n edgecore-system deploy/audit-logger --since=1h | \
  jq 'select(.event == "tool_denied")'
# {"agent": "code-reviewer", "tool": "delete_file", "reason": "not in CLIToolBinding"}
```

---

## 10. What You Have Built

```
+----------------------------------+
| AmbientAgentTrigger              |
| fires on GitHub PR webhook       |
| scales from 0 to 1 pod           |
+----------------------------------+
              |
              | spawns a job
              v
+----------------------------------+
| code-reviewer agent              |
| (PydanticAI + gemma4)            |
+----------------------------------+
              |
              | tool calls (governed by CLIToolBinding)
              v
+----------------------------------+
| CLIToolBinding                   |
| code-reviewer -> code-review-tools|
| allowed: read_file, run_tests,   |
|          list_directory,         |
|          git_status              |
| denied: delete_file, others      |
+----------------------------------+
              |
              | audited, scoped, bounded
              v
+----------------------------------+
| CLIToolRegistry tools            |
| cat, pytest, ls, git status      |
| run with agent identity          |
| logged to audit trail            |
+----------------------------------+
              |
              | review result
              v
+----------------------------------+
| GitHub PR comment                |
| posted via postAction            |
+----------------------------------+
```

---

## FAQ

**Q: Can I add custom tools to the registry?**  
Yes — any executable in the agent's container or in a mounted toolbox volume. Set `command` to the full path (`/usr/local/bin/my-tool`). Keep the `allowedArguments` patterns tight.

**Q: What prevents an agent from calling a tool it's not bound to?**  
The EdgeCore sidecar intercepts all tool calls, checks the `CLIToolBinding`, and denies any tool not in the `allowedTools` list. The agent process itself cannot bypass this — it only knows about the tools the binding exposes.

**Q: How does the AmbientAgentTrigger handle failures?**  
The trigger records every event in a `TriggerHistory` CRD. Failed events are retried up to `spec.retryPolicy.maxRetries` times. After all retries fail, the event is moved to a dead-letter queue (a separate Kubernetes job) for human inspection.

**Q: Can I trigger on S3, Kafka, or other sources?**  
Yes — `spec.trigger.type` can be `webhook`, `kafka`, `s3`, `pubsub`, or `scheduled`. The KEDA scalers handle all of these. For Kafka: set `type: kafka` with `topic`, `brokers`, and `consumer_group`. For S3: set `type: s3` with `bucket` and `prefix`.

**Q: How do I add an approval step for destructive tool calls?**  
Set `destructive: true` in the `CLIToolRegistry` tool definition. When an agent calls a destructive tool, the call is paused and a Slack message / email is sent to the approvers listed in `approvalPolicy`. The approver clicks Approve or Reject, and the pipeline resumes or is aborted.

**Q: What should I do next?**  
You have completed all 10 tutorials! Review the [Architecture Overview](../../docs/03-architecture/01-architecture-overview.md) to see how everything fits together, then explore the [Agent Catalog](../../docs/13-agent-catalog/01-agent-catalog.md) for pre-built agents you can deploy.
