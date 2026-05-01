# Task Log — CLI Tools: Composability Rewrite

## Actions
- Rewrote docs/11-cli-tools/01-cli-tools.md with composability as the core thesis
- Removed CLI-as-MCP section from docs/06-gateway-and-protocols and replaced with CLI Pipeline Gateway section that correctly frames MCP vs CLI as two distinct paradigms
- Security doc CLI policy section kept (pipeline-level OPA, injection detection valid)
- README updated with row for doc 11

## Decisions
- Key insight accepted from user: wrapping CLI as MCP destroys composability value; CLI pipelines are a separate first-class paradigm, not a subset of MCP
- CLIPipelineRequest is the new first-class API object (distinct from MCP tool_call)
- `compose.pipesTo` field in CLIToolRegistry forms a typed composition graph for pipeline suggestion
- Pipeline gateway routes CLIPipelineRequests to agent MicroVM executor, not to MCP endpoint
- `build_argv()` + fd-level pipe wiring used everywhere; shell=True never used (injection prevention)

## Next Steps
- Platform docs complete: 11 documents, composability-first CLI governance model
- Implement edgecore-cli-installer init container and CLICredentialBroker as Phase 3 deliverables

## Lessons
- CLI composability (Unix pipe/stdout→stdin) is fundamentally different from MCP RPC; treating them as equivalent loses the core value proposition of CLI tools in AI agent workflows
