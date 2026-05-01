# Multi-modal Agent Architecture

> **Cross-refs:** [Manifesto](../../MANIFESTO.md) | [SOTA Assessment](../00-sota-assessment/01-sota-assessment.md) | [Architecture](../03-architecture/01-architecture-overview.md) | [Agent Frameworks](../04-agent-frameworks/01-agent-frameworks.md) | [Compute Plane](../05-compute-plane/01-compute-plane.md) | [Observability](../09-observability/01-observability.md) | [Evaluation](../16-evaluation/01-evaluation.md) | [Roadmap](../10-roadmap/01-roadmap.md) | [Gateway & Protocols](../06-gateway-and-protocols/01-gateway-and-protocols.md) | [Security](../08-security-and-identity/01-security-and-identity.md) | [Memory & State](../07-memory-and-state/01-memory-and-state.md) | [Delegated Auth](../14-delegated-auth/01-delegated-auth.md) | [CLI Tools](../11-cli-tools/01-cli-tools.md) | [Local Dev](../15-local-dev/01-local-dev.md) | [Problem Space](../02-problem-space/01-problem-space.md)

---

## 0. First Principles

| # | Principle | Why | Concrete Decision |
|---|-----------|-----|-------------------|
| P1 | **Protocol Normalization** | Each modality (voice, vision, text) uses different APIs | All modalities feed into the same MCP tool call abstraction; framework sees a `transcribe_audio` tool, not a Deepgram API |
| P2 | **Low-Latency First** | Voice UX is destroyed by >500ms end-to-end latency | STT → LLM → TTS pipeline targets <800ms; streaming preferred at every stage; VAD for early speech detection |
| P3 | **Model Agnosticism** | STT/TTS/vision provider market is fast-moving | Provider is configurable per `MultimodalAgentDeployment`; swapping Deepgram for Whisper requires one CRD field change |
| P4 | **Graceful Degradation** | Multi-modal stack is complex; partial failures are inevitable | If STT fails, surface a text input fallback; if TTS fails, return text response — never a silent failure |

---

## 1. Why Multi-modal is Essential in 2026

In 2026, restricting agents to text-only I/O is a significant competitive disadvantage. Every major agent platform ships multi-modal support. This document covers Gap G6 from the [SOTA Assessment](../00-sota-assessment/01-sota-assessment.md) and is planned for Phase 3 in the [Roadmap](../10-roadmap/01-roadmap.md).

| Platform | Voice | Image | Video | Code Execution |
|----------|-------|-------|-------|----------------|
| Google ADK 2.0 | ✓ (Gemini Live) | ✓ | ✓ | ✓ |
| OpenAI Agents SDK | ✓ (Realtime API) | ✓ | ✗ | ✓ |
| Microsoft Copilot | ✓ | ✓ | ✗ | ✓ |
| **EdgeCore Phase 1-2** | **✗** | **✗** | **✗** | **✓** |
| **EdgeCore Phase 3+** | **✓** | **✓** | **✓** | **✓** |

Multi-modal enables agent use cases that text-only cannot serve:
- **Customer service**: Voice-first interfaces (phone bots, voice assistants)
- **Visual analysis**: Document understanding, image inspection, diagram analysis
- **Real-time assistance**: Live video feed analysis, screen sharing
- **Accessibility**: Voice-only users, visual impairment accommodations

---

## 2. Multi-modal Architecture Overview

```
EdgeCore Multi-modal Architecture (Phase 3)

+------------------------------------------------------------------+
|                     CLIENT LAYER                                  |
|                                                                   |
| Web/Mobile App   Phone (WebRTC)   IoT Device   Desktop Client    |
|                                                                   |
+--------+------------------+-------------------+------------------+
         |                  |                   |
         | HTTP/WS          | WebRTC/SIP        | gRPC/HTTP
         v                  v                   v
+------------------------------------------------------------------+
|                  ISTIO INGRESS GATEWAY                           |
|  - TLS termination   - WebSocket upgrade                         |
|  - Audio/video routing (WebRTC media relay)                      |
+--------+------------------+-------------------+------------------+
         |                  |                   |
         v                  v                   v
+----------+   +--------------------+   +------------------+
| Text     |   | Voice Agent        |   | Vision Agent     |
| Agent    |   | MicroVM            |   | MicroVM          |
| (existing|   |  +-------------+   |   |  +------------+  |
|          |   |  | STT Engine  |   |   |  | Vision LLM |  |
|          |   |  | (Whisper /  |   |   |  | (Gemini/   |  |
|          |   |  |  Deepgram)  |   |   |  |  GPT-4V)   |  |
|          |   |  +------+------+   |   |  +----+-------+  |
|          |   |         |          |   |       |           |
|          |   |  +------+------+   |   |  +----+-------+  |
|          |   |  | LLM Agent   |   |   |  | MCP Tools  |  |
|          |   |  | (reasoning) |   |   |  | (annotate, |  |
|          |   |  +------+------+   |   |  |  describe) |  |
|          |   |         |          |   |  +------------+  |
|          |   |  +------+------+   |   +------------------+
|          |   |  | TTS Engine  |   |
|          |   |  | (ElevenLabs |   |
|          |   |  |  OpenAI TTS)|   |
|          |   |  +-------------+   |
|          |   +--------------------+
+----------+
         |
         v
+------------------------------------------------------------------+
|              SHARED PLATFORM SERVICES                            |
| LLM Gateway  |  Dapr State  |  pgvector  |  OTel Tracing        |
+------------------------------------------------------------------+
```

---

## 3. Voice Agent Architecture

> Voice agents run inside the same Kata+Firecracker MicroVMs as text agents — see [Compute Plane](../05-compute-plane/01-compute-plane.md) for isolation details. All audio I/O is untrusted input processed through the [Security](../08-security-and-identity/01-security-and-identity.md) Layer 4 sanitization. Session state (conversation history, partial transcripts) maps to Tier 2 of the [Memory & State](../07-memory-and-state/01-memory-and-state.md) three-tier model.

### 3.1 Voice Pipeline Components

A voice agent consists of three sequential stages: Speech-to-Text (STT), LLM reasoning, and Text-to-Speech (TTS).

```
Voice Agent Processing Pipeline

Incoming audio stream
        |
        v
+-------------------+
| Audio chunker     |   Real-time streaming: chunk every 100-500ms
| (VAD: Voice       |   VAD = Voice Activity Detection
|  Activity         |   Silence → end of utterance → send to STT
|  Detection)       |
+--------+----------+
         |  audio chunks
         v
+-------------------+
| STT Engine        |   Whisper (local) or Deepgram (cloud)
| Speech-to-Text    |   Output: transcript text
| Latency: 50-200ms |
+--------+----------+
         |  text transcript
         v
+-------------------+
| LLM Agent         |   Standard EdgeCore agent (ADK/LangGraph/etc.)
| (reasoning +      |   Can use ALL tools (search, database, etc.)
|  tool use)        |   Returns: text response
| Latency: 500-2000ms
+--------+----------+
         |  text response
         v
+-------------------+
| TTS Engine        |   ElevenLabs, OpenAI TTS, or Kokoro (local)
| Text-to-Speech    |   Output: audio stream
| Latency: 50-300ms |
+--------+----------+
         |  audio stream
         v
    Outgoing audio
    (WebSocket or WebRTC)
```

### 3.2 Latency Budget for Voice

```
Target: < 700ms end-to-end latency (human conversation threshold)

Component           Target  Budget
-------------------+-------+-------
Audio streaming    |   50ms | capture → server
STT               |  150ms | transcript
LLM (first token) |  300ms | reasoning (streaming TTS!)
TTS (first chunk)  |  100ms | synthesis
Audio playback     |   50ms | network → speaker
-------------------+-------+-------
Total              |  650ms | within human threshold

KEY: Stream TTS while LLM is generating (token-by-token TTS synthesis)
     Do NOT wait for full LLM response before starting TTS.
```

### 3.3 Voice Agent MicroVM Configuration

```yaml
apiVersion: edgecore.io/v1
kind: AgentDeployment
metadata:
  name: voice-customer-service
  namespace: agents
spec:
  image: my-registry/voice-agent:v1
  
  compute:
    runtime: kata-fc
    cpu: "2"                    # More CPU for STT/TTS processing
    memory: "4Gi"
    
  # Voice-specific settings
  voice:
    enabled: true
    stt:
      provider: deepgram        # or: whisper-local, azure-speech
      model: nova-3             # Deepgram model
      language: en-US
      credentialRef: deepgram-credentials
      
    tts:
      provider: openai          # or: elevenlabs, kokoro-local
      voice: alloy              # OpenAI voice
      speed: 1.1                # Slightly faster for phone interactions
      credentialRef: openai-tts-credentials
      
    # Voice activity detection
    vad:
      silenceThresholdMs: 500   # 500ms silence = end of utterance
      
  # WebSocket endpoint for audio streaming
  networking:
    protocol: websocket
    port: 8765
    path: /voice/stream
```

### 3.4 ADK 2.0 Voice Agent (Gemini Live API)

Google ADK 2.0 provides native Gemini Live API support for voice:

```python
# ADK 2.0 Gemini Live API voice agent
from google.adk.agents import LiveAgent
from google.adk.tools import google_search, code_execution

# Gemini Live API agent with voice
voice_agent = LiveAgent(
    name="customer_service_voice",
    model="gemini-live-flash",          # Gemini Live API model
    instruction="""You are a helpful customer service agent.
    Speak naturally, use short sentences. 
    Always confirm understanding before taking actions.""",
    tools=[google_search, code_execution],
    
    # ADK 2.0 Live API settings
    voice_config={
        "voice_name": "Puck",           # Gemini voice
        "language_code": "en-US",
    },
    
    # Interruption handling (user can interrupt mid-response)
    allow_interruptions=True,
    
    # Turn detection
    turn_detection={
        "type": "server_vad",           # Server-side VAD
        "silence_duration_ms": 500,
    },
)
```

### 3.5 OpenAI Agents SDK Realtime Agent

```python
# OpenAI Agents SDK Realtime Agent
from agents.voice import VoicePipeline, WebRTCSession
from agents import Agent, function_tool

@function_tool
async def lookup_order(order_id: str) -> dict:
    """Look up an order by ID."""
    # ... database lookup ...
    return {"status": "shipped", "eta": "2026-05-05"}

text_agent = Agent(
    name="customer_service",
    instructions="Help customers with their orders. Be concise.",
    tools=[lookup_order],
)

# Wrap in voice pipeline
voice_pipeline = VoicePipeline(agent=text_agent)

# WebRTC session handler
async def handle_call(session: WebRTCSession):
    async with voice_pipeline.run(session) as result:
        await result.stream_to_session()
```

---

## 4. Vision Agent Architecture

> Vision artifacts (images, video frames) are stored in the Tier 3 Artifacts API — see [Memory & State](../07-memory-and-state/01-memory-and-state.md). Model credentials for vision LLM calls follow the [Delegated Auth](../14-delegated-auth/01-delegated-auth.md) short-lived token pattern. Vision tool calls route through the [Gateway & Protocols](../06-gateway-and-protocols/01-gateway-and-protocols.md) MCP gateway.

### 4.1 Image Analysis Pipeline

```
Vision Agent Processing Flow

User uploads image
        |
        v
+-------------------+
| Artifacts Store   |   Image stored as artifact: art_01JVZXX
| (MinIO/S3)        |   Returns: signed URL or base64
+--------+----------+
         |  image URL/bytes
         v
+-------------------+
| Vision LLM call   |   Multimodal LLM (Gemini, GPT-4V, Claude 3)
| (image + text     |   Input: [image] + [task instruction]
|  prompt)          |   Output: text description / analysis
| Latency: 1-3s     |
+--------+----------+
         |  structured analysis
         v
+-------------------+
| Agent reasoning   |   Standard text-based agent reasoning
| (optional tools)  |   Uses vision output as context
| (e.g., annotate,  |
|  crop, compare)   |
+--------+----------+
         |
         v
    Response to user
```

### 4.2 Vision Agent Example

```python
# Vision agent with ADK 2.0
from google.adk.agents import LlmAgent
from google.adk.tools import artifact_tool
from PIL import Image
import base64, io

async def analyze_image(image_artifact_id: str, 
                         task: str) -> str:
    """Analyze an image artifact."""
    # Load image from artifacts store
    image_bytes = await ArtifactService.download(image_artifact_id)
    image_b64 = base64.b64encode(image_bytes).decode()
    
    # Call vision LLM with image
    response = await llm_client.messages.create(
        model="claude-sonnet-4-5",
        max_tokens=1000,
        messages=[{
            "role": "user",
            "content": [
                {
                    "type": "image",
                    "source": {
                        "type": "base64",
                        "media_type": "image/jpeg",
                        "data": image_b64,
                    }
                },
                {"type": "text", "text": task}
            ]
        }]
    )
    return response.content[0].text

vision_agent = LlmAgent(
    name="document_analyzer",
    model="gemini-flash-latest",
    instruction="Analyze documents, charts, and images provided by users.",
    tools=[analyze_image, artifact_tool.upload, artifact_tool.download],
)
```

### 4.3 Vision Agent Kubernetes Configuration

```yaml
apiVersion: edgecore.io/v1
kind: AgentDeployment
metadata:
  name: document-analyzer
  namespace: agents
spec:
  image: my-registry/vision-agent:v1
  
  compute:
    runtime: kata-fc
    cpu: "2"
    memory: "4Gi"               # More memory for image processing
    
  vision:
    enabled: true
    maxImageSizeMB: 20          # Reject images > 20MB
    supportedFormats: [jpeg, png, webp, pdf]
    pdfToImageEnabled: true     # Convert PDF pages to images
    
  # Access to artifacts store for image storage
  artifacts:
    enabled: true
    bucketRef: edgecore-artifacts
```

---

## 5. Istio WebSocket Routing for Voice Agents

Voice agents require WebSocket connections with specific routing rules:

```yaml
# Istio VirtualService for voice agent WebSocket traffic
apiVersion: networking.istio.io/v1beta1
kind: VirtualService
metadata:
  name: voice-agent-vs
  namespace: agents
spec:
  hosts:
    - voice.agents.edgecore.internal
  http:
    - match:
        - headers:
            upgrade:
              exact: websocket     # WebSocket upgrade only
          uri:
            prefix: /voice/
      route:
        - destination:
            host: voice-customer-service
            port:
              number: 8765
      # Keep WebSocket connections alive
      timeout: 0s                   # No timeout for voice streams
      websocketUpgrade: true
      
    # Regular HTTP requests
    - route:
        - destination:
            host: voice-customer-service
            port:
              number: 8080
```

```yaml
# DestinationRule for voice agent connection settings
apiVersion: networking.istio.io/v1beta1
kind: DestinationRule
metadata:
  name: voice-agent-dr
  namespace: agents
spec:
  host: voice-customer-service
  trafficPolicy:
    connectionPool:
      tcp:
        connectTimeout: 5s
        maxConnections: 1000      # Support many concurrent calls
        keepAlive:
          time: 7200s             # 2 hour keepalive (long calls)
          interval: 60s
      http:
        http1MaxPendingRequests: 500
        h2UpgradePolicy: DO_NOT_UPGRADE  # WebSocket needs HTTP/1.1
```

---

## 6. WebRTC Media Relay [Optional, Phase 4]

For production voice deployments with phone integration (SIP) or browser-based WebRTC:

```
WebRTC Architecture

Browser/Phone
     |
     | WebRTC (UDP/DTLS/SRTP)
     v
+------------------+
| Coturn TURN      |   Media relay for NAT traversal
| Server           |   Required for phone/mobile clients
+--------+---------+
         |
         | RTP/SRTP audio stream
         v
+------------------+
| Voice Agent      |   Receives audio, processes via STT/LLM/TTS
| MicroVM          |   Returns audio stream to TURN server
+------------------+
```

```yaml
# Coturn TURN server deployment (Phase 4, optional)
apiVersion: apps/v1
kind: Deployment
metadata:
  name: coturn
  namespace: media
spec:
  replicas: 2
  selector:
    matchLabels:
      app: coturn
  template:
    spec:
      containers:
        - name: coturn
          image: coturn/coturn:latest
          env:
            - name: TURN_REALM
              value: "edgecore.internal"
            - name: TURN_SECRET
              valueFrom:
                secretKeyRef:
                  name: coturn-credentials
                  key: secret
```

---

## 7. Multi-modal Agent Cost Model

Multi-modal incurs additional costs beyond text LLM calls:

```
Multi-modal Cost Components (May 2026 estimates)

STT (Speech-to-Text):
  Deepgram Nova-3: $0.0043/min
  OpenAI Whisper:  $0.006/min
  Local Whisper:   ~$0.001/min (compute cost only)

TTS (Text-to-Speech):
  OpenAI TTS HD:   $0.030/1K characters
  ElevenLabs:      $0.022/1K characters (Creator plan)
  Local Kokoro:    ~$0.003/1K chars (GPU amortized)

Vision (Image analysis):
  Claude 3.5 Haiku: ~$0.001 per image (1K input tokens)
  GPT-4o mini:     ~$0.0015 per image
  Gemini Flash:    ~$0.0004 per image (cheapest)

Typical voice call (5 min, 600 words response):
  STT: 5 min × $0.0043 = $0.0215
  LLM: 2K tokens × $0.003 = $0.006
  TTS: 600 words × 5 chars × $0.030/1K = $0.09
  Total: ~$0.12/call
```

**Cost control in EdgeCore**:

```yaml
# Cost limits in AgentDeployment for voice agents
spec:
  voice:
    maxCallDurationMinutes: 10    # Hard cap per call
    maxMonthlyCostUSD: 500        # Monthly budget per agent
    costAlert:
      threshold: 0.80             # Alert at 80% of budget
      webhook: https://slack.../budget-alerts
```

---

## 8. Local/Offline Multi-modal [Phase 4]

For air-gapped or data-sensitive deployments:

```
Local Multi-modal Stack (all on-cluster)

STT: Whisper (faster-whisper, runs on CPU/GPU)
LLM: Llama 3.1, Mistral, Gemma 3 (via llama.cpp or vLLM)
TTS: Kokoro (CPU, <1GB RAM, very fast)
Vision: LLaVA, MiniCPM-V (local multimodal models)

Deployment:
  - Whisper pod: 2 CPU, 4Gi RAM (or 1 GPU for faster)
  - vLLM pod: 4 CPU + GPU (for LLM inference)
  - Kokoro pod: 1 CPU, 512Mi RAM (tiny footprint)
```

```yaml
# Local multi-modal agent (air-gapped)
spec:
  voice:
    stt:
      provider: whisper-local
      endpoint: http://whisper.platform.svc:9000
      model: base.en               # Smallest English model
    tts:
      provider: kokoro-local
      endpoint: http://kokoro.platform.svc:8880
      
  llm:
    gatewayRef: llm-gateway       # Routes to local vLLM
    model: llama-3.1-8b-instruct  # Local model from catalog
```

---

## 9. Roadblocks & Mitigations

| Roadblock | Root Cause | Mitigation |
|-----------|-----------|------------|
| **WebSocket timeout in Istio** | Istio default HTTP timeout is 15s; voice sessions run 5+ min | Set `VirtualService.spec.http.timeout: 0s` for voice routes. Use `DestinationRule` with keepalive settings. |
| **STT accuracy in noisy environments** | Background noise degrades STT accuracy | Add noise cancellation filter (RNNoise, Krisp) before STT. Use Deepgram Nova-3 which has built-in noise suppression. |
| **TTS latency spike on long sentences** | TTS engines generate audio in sentence chunks; long sentences delay first audio | Split LLM output into sentence-sized chunks at punctuation. Start TTS synthesis on first sentence while LLM generates the rest. |
| **Image context length limits** | Large images or many images overflow context | Resize images to max 1024px before sending to vision LLM. Use the Artifacts API — don't embed raw base64 in context. |
| **Firecracker does not have audio device emulation** | Firecracker only emulates 5 device types; audio is not one | Voice agent doesn't need an audio device. STT/TTS happen in userspace via APIs (HTTP/WebSocket to Deepgram/ElevenLabs). No device passthrough needed. |
| **WebRTC NAT traversal for on-prem** | UDP/DTLS requires STUN/TURN; on-prem firewalls block UDP | Deploy Coturn TURN server at network edge. Use TCP-TURN as fallback. Document firewall rules for WebRTC ports (UDP 40000-65535). |

---

## 10. Frequently Asked Questions

**Q: Does voice require GPU in the MicroVM?**
> For cloud STT/TTS (Deepgram, ElevenLabs, OpenAI), no GPU needed in the agent MicroVM. The STT/TTS processing happens at the provider's cloud. For local/offline STT with Whisper, a GPU pod handles transcription via HTTP API (not inside each agent MicroVM). No GPU passthrough to MicroVMs is required for voice agents.

**Q: How does a voice agent handle call interruptions?**
> ADK 2.0 Gemini Live supports `allow_interruptions=True` natively. For OpenAI Agents SDK Realtime, the SDK handles interruption detection automatically. For custom voice pipelines, implement Voice Activity Detection (VAD) to detect when the user starts speaking mid-response; cancel the current TTS stream and restart the LLM with the new utterance.

**Q: Can I use EdgeCore voice agents with phone systems (Twilio, Vonage)?**
> Yes. Twilio and Vonage provide Media Streams (WebSocket audio) and BiDirectional Streaming APIs that connect to EdgeCore voice agent WebSocket endpoints. Twilio's `<Stream>` TwiML verb streams audio to a WebSocket URL — point it to your EdgeCore voice agent.

**Q: What's the minimum viable voice setup (cheapest)?**
> Minimal voice: Whisper (self-hosted, ~$0/min) + Llama 3.1 (self-hosted, ~$0.001/min) + Kokoro TTS (self-hosted, ~$0/min). Total: ~$0.001/call for compute. Requires 1 GPU pod for Whisper+LLaMA, 1 CPU pod for Kokoro. Quality is lower than cloud APIs but acceptable for internal tools.

**Q: How are multi-modal agent outputs evaluated?**
> Voice agent quality evaluation uses: (1) Word Error Rate (WER) for STT accuracy, (2) LLM judge on transcribed agent responses for quality, (3) Mean Opinion Score (MOS) for TTS quality (human or automated using UTMOS). See [Evaluation Framework](../16-evaluation/01-evaluation.md) for integration.

**Q: Can a single agent handle both text and voice interactions?**
> Yes. Deploy the text agent as normal. Add a voice agent deployment that wraps the same agent logic with STT/TTS layers. Route `/text/*` to the text deployment and `/voice/*` to the voice deployment. Both use the same session state (Dapr), so a user can switch from text to voice mid-conversation.

---

## 11. Official Resources

> Components and standards for multi-modal agent architectures. Links verified May 2026.

### Voice Pipeline

| Component | Official Link | Role |
|-----------|--------------|------|
| Deepgram | [developers.deepgram.com](https://developers.deepgram.com/) | Real-time STT; Nova-3 model; <300ms latency |
| OpenAI TTS | [platform.openai.com/docs/guides/text-to-speech](https://platform.openai.com/docs/guides/text-to-speech) | High-quality TTS; HD voices |
| OpenAI Realtime API | [platform.openai.com/docs/guides/realtime](https://platform.openai.com/docs/guides/realtime) | End-to-end voice with `gpt-realtime-1.5`; no STT/TTS split |
| Whisper | [github.com/openai/whisper](https://github.com/openai/whisper) | Open-source STT model; on-prem option |
| Kokoro TTS | [github.com/hexgrad/kokoro](https://github.com/hexgrad/kokoro) | Open-source TTS; self-hosted option |
| ElevenLabs | [elevenlabs.io/docs](https://elevenlabs.io/docs/) | High-fidelity TTS; voice cloning |
| Pipecat | [pipecat.ai](https://www.pipecat.ai/) | Open-source voice agent framework |

### Multi-modal LLM APIs

| Component | Official Link | Capabilities |
|-----------|--------------|-------------|
| Gemini Live API | [ai.google.dev/gemini-api/docs/live](https://ai.google.dev/gemini-api/docs/live) | ADK 2.0 real-time audio + video + image |
| GPT-4o Audio | [platform.openai.com/docs/guides/audio](https://platform.openai.com/docs/guides/audio) | Audio input + output |
| Claude 3.5 Vision | [docs.anthropic.com/claude/docs/vision](https://docs.anthropic.com/claude/docs/vision) | Image understanding |

### Networking

| Standard/Component | Official Link | Role |
|-------------------|--------------|------|
| W3C WebRTC | [w3.org/TR/webrtc](https://www.w3.org/TR/webrtc/) | Browser audio/video streaming |
| Twilio Media Streams | [twilio.com/docs/voice/media-streams](https://www.twilio.com/docs/voice/media-streams) | Telephony WebSocket bridge |
| Agora | [agora.io/en/products/voice-calling](https://www.agora.io/en/products/voice-calling/) | WebRTC infrastructure for scale |
| Istio WebSocket | [istio.io/latest/docs/ops/configuration/traffic-management/protocol-selection](https://istio.io/latest/docs/ops/configuration/traffic-management/protocol-selection/) | Long-lived connection support |
