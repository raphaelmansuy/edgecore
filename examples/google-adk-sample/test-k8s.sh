#!/usr/bin/env bash
# =============================================================================
# test-k8s.sh — End-to-end curl test suite for Cosmic Quest
#
# Works against any running instance: local dev, Docker, or Kubernetes.
#
# Usage:
#   ./test-k8s.sh                        # auto-detect port
#   ./test-k8s.sh http://localhost:8080  # explicit URL
#   ./test-k8s.sh http://localhost:9090  # custom port
#   ./test-k8s.sh http://my-cluster/     # k8s via ingress
# =============================================================================

set -euo pipefail

# ---- auto-detect base URL if not provided ------------------------------------

_AUTO_DETECT_PORTS=(8080 8081 8082 8181 8000 9000)

if [[ -n "${1:-}" ]]; then
  BASE_URL="$1"
else
  BASE_URL=""
  _PROBE_TMP=$(mktemp)
  for _PORT in "${_AUTO_DETECT_PORTS[@]}"; do
    _CODE=$(curl -s --max-time 2 "http://localhost:${_PORT}/health" \
      -w "%{http_code}" -o "$_PROBE_TMP" 2>/dev/null || true)
    _BODY=$(cat "$_PROBE_TMP" 2>/dev/null || echo "")
    if [[ "$_CODE" == "200" ]] && \
       echo "$_BODY" | python3 -c \
         "import sys,json; d=json.load(sys.stdin); assert d.get('agent')=='cosmic-quest'" \
         2>/dev/null; then
      BASE_URL="http://localhost:${_PORT}"
      break
    fi
  done
  rm -f "$_PROBE_TMP"
  if [[ -z "$BASE_URL" ]]; then
    BASE_URL="http://localhost:8080"   # keep as reference in error messages
  fi
fi

PASS=0
FAIL=0
SKIP=0

# ---- colours -----------------------------------------------------------------
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
CYAN='\033[0;36m'
BOLD='\033[1m'
RESET='\033[0m'

# ---- helpers -----------------------------------------------------------------

ok()   { echo -e "  ${GREEN}✓${RESET} $*"; PASS=$((PASS+1)); }
fail() { echo -e "  ${RED}✗${RESET} $*"; FAIL=$((FAIL+1)); }
skip() { echo -e "  ${YELLOW}⏭${RESET} $*"; SKIP=$((SKIP+1)); }
header() { echo -e "\n${BOLD}${CYAN}$*${RESET}"; }

assert_status() {
  local label="$1" expected="$2" actual="$3"
  if [[ "$actual" == "$expected" ]]; then
    ok "$label — HTTP $actual"
  else
    fail "$label — expected HTTP $expected, got HTTP $actual"
  fi
}

assert_json_field() {
  local label="$1" field="$2" body="$3"
  if echo "$body" | python3 -c "import sys,json; d=json.load(sys.stdin); assert '$field' in d" 2>/dev/null; then
    ok "$label — field '$field' present"
  else
    fail "$label — field '$field' missing in response body"
  fi
}

assert_contains() {
  local label="$1" needle="$2" haystack="$3"
  if echo "$haystack" | grep -qi "$needle"; then
    ok "$label — contains '$needle'"
  else
    fail "$label — '$needle' not found in response"
  fi
}

assert_not_contains() {
  local label="$1" needle="$2" haystack="$3"
  if ! echo "$haystack" | grep -qi "$needle"; then
    ok "$label — does not contain '$needle'"
  else
    fail "$label — response unexpectedly contains '$needle'"
  fi
}

# ---- prerequisite check ------------------------------------------------------

header "Prerequisites"

if ! command -v curl &>/dev/null; then
  echo -e "${RED}ERROR: curl is not installed${RESET}" >&2
  exit 1
fi
ok "curl available"

if ! command -v python3 &>/dev/null; then
  echo -e "${RED}ERROR: python3 is not installed${RESET}" >&2
  exit 1
fi
ok "python3 available"

echo ""
echo -e "${BOLD}Target: ${BASE_URL}${RESET}"

# ---- connectivity check ------------------------------------------------------

header "Connectivity"

HEALTH_TMPFILE=$(mktemp)
HTTP_CODE=$(curl -s --max-time 5 "${BASE_URL}/health" -w "%{http_code}" -o "$HEALTH_TMPFILE" 2>/dev/null)
HEALTH_BODY=$(cat "$HEALTH_TMPFILE" 2>/dev/null || echo "")
rm -f "$HEALTH_TMPFILE"

if [[ "$HTTP_CODE" == "000" ]]; then
  fail "No response from ${BASE_URL} (connection refused or timeout)"
  echo ""
  echo -e "${RED}Cannot continue — nothing is listening on ${BASE_URL}.${RESET}"
  echo "  Start the server first:"
  echo "    python server.py                             # local dev (default port 8080)"
  echo "    PORT=8181 python server.py                   # custom port"
  echo "    kubectl port-forward svc/cosmic-quest 8080:80  # kubernetes"
  echo ""
  echo "  Then re-run:"
  echo "    ./test-k8s.sh http://localhost:8080"
  exit 1
elif [[ "$HTTP_CODE" != "200" ]]; then
  # Something is listening but it isn't cosmic-quest (e.g. another service on port 8080)
  fail "Port occupied by a different service at ${BASE_URL} (HTTP ${HTTP_CODE})"
  echo ""
  echo -e "${RED}Cannot continue — got HTTP ${HTTP_CODE} from ${BASE_URL}/health.${RESET}"
  echo "  Port 8080 is in use by another process. Try a different port:"
  echo "    PORT=8181 python server.py                   # run on 8181"
  echo "    ./test-k8s.sh http://localhost:8181          # then test on 8181"
  echo ""
  echo "  For Kubernetes port-forward, pick a free local port:"
  echo "    kubectl port-forward svc/cosmic-quest 8181:80"
  echo "    ./test-k8s.sh http://localhost:8181"
  echo ""
  echo "  To find what is using port 8080:"
  echo "    lsof -i :8080"
  exit 1
else
  # Verify we're actually talking to cosmic-quest, not a different server
  if echo "$HEALTH_BODY" | python3 -c "import sys,json; d=json.load(sys.stdin); assert d.get('agent')=='cosmic-quest'" 2>/dev/null; then
    ok "cosmic-quest server reachable at ${BASE_URL}"
  else
    ok "Server reachable at ${BASE_URL} (HTTP 200 — agent identity unconfirmed)"
  fi
fi

# ---- health endpoints --------------------------------------------------------

header "Health Endpoints"

BODY=$(curl -s "${BASE_URL}/health")
STATUS=$(curl -s -o /dev/null -w "%{http_code}" "${BASE_URL}/health")
assert_status "GET /health" "200" "$STATUS"
assert_json_field "GET /health" "status" "$BODY"
assert_json_field "GET /health" "uptime_seconds" "$BODY"
assert_json_field "GET /health" "destinations_loaded" "$BODY"
assert_contains "GET /health — status=ok" "ok" "$BODY"

STATUS=$(curl -s -o /dev/null -w "%{http_code}" "${BASE_URL}/health/live")
assert_status "GET /health/live" "200" "$STATUS"

BODY=$(curl -s "${BASE_URL}/health/ready")
STATUS=$(curl -s -o /dev/null -w "%{http_code}" "${BASE_URL}/health/ready")
assert_status "GET /health/ready" "200" "$STATUS"
assert_contains "GET /health/ready — status=ready" "ready" "$BODY"

# ---- destinations catalogue --------------------------------------------------

header "Destinations Catalogue (no LLM)"

BODY=$(curl -s "${BASE_URL}/destinations")
STATUS=$(curl -s -o /dev/null -w "%{http_code}" "${BASE_URL}/destinations")
assert_status "GET /destinations" "200" "$STATUS"
assert_json_field "GET /destinations" "destinations" "$BODY"
assert_json_field "GET /destinations" "count" "$BODY"

COUNT=$(echo "$BODY" | python3 -c "import sys,json; d=json.load(sys.stdin); print(d['count'])" 2>/dev/null || echo "0")
if [[ "$COUNT" -ge "5" ]]; then
  ok "GET /destinations — $COUNT destinations loaded"
else
  fail "GET /destinations — expected >=5 destinations, got $COUNT"
fi

for DEST in moon mars europa titan enceladus; do
  BODY=$(curl -s "${BASE_URL}/destinations/${DEST}")
  STATUS=$(curl -s -o /dev/null -w "%{http_code}" "${BASE_URL}/destinations/${DEST}")
  assert_status "GET /destinations/${DEST}" "200" "$STATUS"
  assert_json_field "GET /destinations/${DEST}" "fun_facts" "$BODY"
done

# Test case-insensitive lookup
STATUS=$(curl -s -o /dev/null -w "%{http_code}" "${BASE_URL}/destinations/MARS")
assert_status "GET /destinations/MARS (case-insensitive)" "200" "$STATUS"

# Test 404 for unknown destination
STATUS=$(curl -s -o /dev/null -w "%{http_code}" "${BASE_URL}/destinations/pluto")
assert_status "GET /destinations/pluto — 404 expected" "404" "$STATUS"

# ---- mission endpoint validation (no LLM) ------------------------------------

header "Mission Endpoint Validation (no LLM)"

STATUS=$(curl -s -o /dev/null -w "%{http_code}" \
  -X POST "${BASE_URL}/mission" \
  -H "Content-Type: application/json" \
  -d '{"destination":"pluto","crew_size":3}')
assert_status "POST /mission with unknown destination — 400 expected" "400" "$STATUS"

STATUS=$(curl -s -o /dev/null -w "%{http_code}" \
  -X POST "${BASE_URL}/mission" \
  -H "Content-Type: application/json" \
  -d '{"destination":"mars","crew_size":0}')
assert_status "POST /mission with crew_size=0 — 400 expected" "400" "$STATUS"

STATUS=$(curl -s -o /dev/null -w "%{http_code}" \
  -X POST "${BASE_URL}/mission" \
  -H "Content-Type: application/json" \
  -d '{"destination":"mars","crew_size":50}')
assert_status "POST /mission with crew_size=50 — 400 expected" "400" "$STATUS"

STATUS=$(curl -s -o /dev/null -w "%{http_code}" \
  -X POST "${BASE_URL}/mission" \
  -H "Content-Type: application/json" \
  -d '{"destination":"mars","crew_size":3,"spacecraft_dry_mass_kg":-1}')
assert_status "POST /mission with negative mass — 400 expected" "400" "$STATUS"

# ---- LLM integration check ---------------------------------------------------

header "LLM Integration (POST /mission)"
echo -e "  ${YELLOW}Note: this requires Ollama + gemma4:latest. May take 60–120 seconds.${RESET}"

MISSION_JSON='{
  "destination": "moon",
  "crew_size": 2,
  "mission_name": "K8s E2E Test",
  "spacecraft_dry_mass_kg": 30000
}'

echo -e "  Sending Moon mission request (up to 3 attempts)..."
MISSION_STATUS="000"
MISSION_BODY="{}"
for ATTEMPT in 1 2 3; do
  MISSION_TMPFILE=$(mktemp)
  MISSION_STATUS=$(curl -s --max-time 180 \
    -X POST "${BASE_URL}/mission" \
    -H "Content-Type: application/json" \
    -d "$MISSION_JSON" \
    -w "%{http_code}" \
    -o "$MISSION_TMPFILE" 2>/dev/null)
  MISSION_BODY=$(cat "$MISSION_TMPFILE" 2>/dev/null || echo '{}')
  rm -f "$MISSION_TMPFILE"

  BRIEF=$(echo "$MISSION_BODY" | python3 -c "import sys,json; d=json.load(sys.stdin); print(d.get('brief',''))" 2>/dev/null || echo "")
  if [[ "$MISSION_STATUS" == "200" && ${#BRIEF} -gt 100 ]]; then
    echo -e "  Attempt $ATTEMPT succeeded."
    break
  fi
  if [[ "$ATTEMPT" -lt 3 ]]; then
    echo -e "  ${YELLOW}Attempt $ATTEMPT: LLM busy or timed out — retrying in 5s...${RESET}"
    sleep 5
  fi
done

assert_status "POST /mission (Moon, 2 crew)" "200" "$MISSION_STATUS"

if [[ "$MISSION_STATUS" == "200" ]]; then
  assert_json_field "POST /mission — 'brief' field" "brief" "$MISSION_BODY"
  assert_json_field "POST /mission — 'destination' field" "destination" "$MISSION_BODY"

  BRIEF=$(echo "$MISSION_BODY" | python3 -c "import sys,json; d=json.load(sys.stdin); print(d.get('brief',''))" 2>/dev/null || echo "")
  BRIEF_LEN=${#BRIEF}

  if [[ "$BRIEF_LEN" -gt "100" ]]; then
    ok "POST /mission — brief is substantial ($BRIEF_LEN chars)"
  else
    fail "POST /mission — brief too short ($BRIEF_LEN chars): ${BRIEF:0:80}"
  fi

  assert_not_contains "POST /mission — no fallback error" \
    "Mission planning failed" "$BRIEF"

  # ---- pretty-print question / answer ---------------------------------------
  if [[ "$BRIEF_LEN" -gt "100" ]]; then
    DEST=$(echo "$MISSION_BODY"  | python3 -c "import sys,json; d=json.load(sys.stdin); print(d.get('destination','?').title())" 2>/dev/null || echo "Moon")
    CREW=$(echo "$MISSION_JSON"  | python3 -c "import sys,json; d=json.load(sys.stdin); print(d.get('crew_size','?'))"          2>/dev/null || echo "2")
    NAME=$(echo "$MISSION_JSON"  | python3 -c "import sys,json; d=json.load(sys.stdin); print(d.get('mission_name','?'))"       2>/dev/null || echo "K8s E2E Test")
    MASS=$(echo "$MISSION_JSON"  | python3 -c "import sys,json; d=json.load(sys.stdin); print(d.get('spacecraft_dry_mass_kg','?'))" 2>/dev/null || echo "30000")

    echo ""
    echo -e "${BOLD}${CYAN}  ┌─ Mission Request ──────────────────────────────────────────────────┐${RESET}"
    printf  "${BOLD}${CYAN}  │${RESET}  %-68s${BOLD}${CYAN}│${RESET}\n" ""
    printf  "${BOLD}${CYAN}  │${RESET}  %-68s${BOLD}${CYAN}│${RESET}\n" "Mission name : $NAME"
    printf  "${BOLD}${CYAN}  │${RESET}  %-68s${BOLD}${CYAN}│${RESET}\n" "Destination  : $DEST"
    printf  "${BOLD}${CYAN}  │${RESET}  %-68s${BOLD}${CYAN}│${RESET}\n" "Crew size    : $CREW astronauts"
    printf  "${BOLD}${CYAN}  │${RESET}  %-68s${BOLD}${CYAN}│${RESET}\n" "Dry mass     : ${MASS} kg"
    printf  "${BOLD}${CYAN}  │${RESET}  %-68s${BOLD}${CYAN}│${RESET}\n" ""
    echo -e "${BOLD}${CYAN}  └────────────────────────────────────────────────────────────────────┘${RESET}"

    echo ""
    echo -e "${BOLD}${GREEN}  ┌─ Agent Response ────────────────────────────────────────────────────┐${RESET}"
    echo -e "${BOLD}${GREEN}  │${RESET}"
    # Wrap the brief at 70 chars and indent each line
    echo "$BRIEF" | python3 -c "
import sys, textwrap
text = sys.stdin.read().strip()
for paragraph in text.split('\n'):
    if not paragraph.strip():
        print('  \u2502')
        continue
    for line in textwrap.wrap(paragraph, width=70) or ['']:
        print(f'  \u2502  {line}')
"
    echo -e "${BOLD}${GREEN}  │${RESET}"
    echo -e "${BOLD}${GREEN}  └────────────────────────────────────────────────────────────────────┘${RESET}"
    echo ""
  fi
else
  skip "POST /mission LLM assertions skipped (server unavailable or LLM not responding)"
fi

# ---- chat endpoint -----------------------------------------------------------

header "Chat Endpoint (POST /chat)"

CHAT_STATUS=$(curl -s -o /dev/null -w "%{http_code}" --max-time 10 \
  -X POST "${BASE_URL}/chat" \
  -H "Content-Type: application/json" \
  -d '{"messages":[]}' 2>/dev/null)

assert_status "POST /chat with no user messages — 400 expected" "400" "$CHAT_STATUS"

# ---- OpenAPI docs -----------------------------------------------------------

header "API Documentation"

STATUS=$(curl -s -o /dev/null -w "%{http_code}" "${BASE_URL}/docs")
assert_status "GET /docs (Swagger UI)" "200" "$STATUS"

STATUS=$(curl -s -o /dev/null -w "%{http_code}" "${BASE_URL}/openapi.json")
assert_status "GET /openapi.json" "200" "$STATUS"

# ---- summary ----------------------------------------------------------------

echo ""
echo -e "${BOLD}═══════════════════════════════════════${RESET}"
TOTAL=$((PASS+FAIL+SKIP))
echo -e "${BOLD}Results: ${TOTAL} checks${RESET}"
echo -e "  ${GREEN}Passed : ${PASS}${RESET}"
if [[ "$FAIL" -gt 0 ]]; then
  echo -e "  ${RED}Failed : ${FAIL}${RESET}"
else
  echo -e "  Failed : ${FAIL}"
fi
if [[ "$SKIP" -gt 0 ]]; then
  echo -e "  ${YELLOW}Skipped: ${SKIP}${RESET}"
fi
echo -e "${BOLD}═══════════════════════════════════════${RESET}"

if [[ "$FAIL" -gt 0 ]]; then
  echo ""
  echo -e "${RED}${BOLD}FAILED${RESET} — $FAIL check(s) did not pass."
  exit 1
else
  echo ""
  echo -e "${GREEN}${BOLD}ALL CHECKS PASSED${RESET}"
  exit 0
fi
