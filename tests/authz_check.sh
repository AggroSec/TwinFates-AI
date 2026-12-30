#!/usr/bin/env bash
# Cross-user authorization check (IDOR regression test).
# Registers two throwaway users, gives each a campaign, then has bob try to reach alice's data.
# Every cross-user request is rejected before the AI is called, so this costs no OpenRouter quota.
#
# Usage: server running, then   ./tests/authz_check.sh [base_url]
set -uo pipefail

BASE="${1:-http://localhost:8080}"
RUN="$(date +%s)"
PASS="correct-horse-battery-staple"
FAILS=0

json() { python3 -c "import sys,json; print(json.load(sys.stdin)$1)"; }

# expect <label> <want_status> <curl args...>
expect() {
  local label="$1" want="$2"; shift 2
  local got
  got=$(curl -s -o /dev/null -w '%{http_code}' "$@")
  if [[ "$got" == "$want" ]]; then
    printf '  PASS  %-58s %s\n' "$label" "$got"
  else
    printf '  FAIL  %-58s got %s, want %s\n' "$label" "$got" "$want"
    FAILS=$((FAILS + 1))
  fi
}

setup_user() { # setup_user <name> -> sets TOKEN, CAMPAIGN, CHARACTER
  local name="$1_$RUN"
  curl -s -X POST "$BASE/auth/register" -d "{\"username\":\"$name\",\"password\":\"$PASS\"}" >/dev/null
  TOKEN=$(curl -s -X POST "$BASE/auth/login" -d "{\"username\":\"$name\",\"password\":\"$PASS\"}" | json "['token']")
  local camp
  camp=$(curl -s -X POST "$BASE/campaigns" -H "Authorization: Bearer $TOKEN" \
    -d "{\"name\":\"authz test\",\"theme\":\"arena\",\"character_name\":\"$1\"}")
  CAMPAIGN=$(echo "$camp" | json "['campaign_id']")
  CHARACTER=$(echo "$camp" | json "['character_id']")
}

echo "Setting up users against $BASE ..."
setup_user alice; A_TOKEN=$TOKEN; A_CAMP=$CAMPAIGN; A_CHAR=$CHARACTER
setup_user bob;   B_TOKEN=$TOKEN; B_CAMP=$CAMPAIGN; B_CHAR=$CHARACTER
FAKE_COMBAT=$(python3 -c 'import uuid; print(uuid.uuid4())')

A=(-H "Authorization: Bearer $A_TOKEN")
B=(-H "Authorization: Bearer $B_TOKEN")

echo "#2 GET /characters/{id}"
expect "no token -> alice's character"                     401 "$BASE/characters/$A_CHAR"
expect "bob -> alice's character"                          404 "${B[@]}" "$BASE/characters/$A_CHAR"
expect "alice -> her own character"                        200 "${A[@]}" "$BASE/characters/$A_CHAR"

echo "#3 GET status effects / combat"
expect "bob -> alice's status effects"                     404 "${B[@]}" "$BASE/characters/$A_CHAR/status_effects"
expect "alice -> her own status effects"                   200 "${A[@]}" "$BASE/characters/$A_CHAR/status_effects"
expect "bob -> unknown combat session"                     404 "${B[@]}" "$BASE/combat/$FAKE_COMBAT"

echo "GET /campaigns/{id}/messages"
expect "bob -> alice's chat history"                       404 "${B[@]}" "$BASE/campaigns/$A_CAMP/messages"
expect "alice -> her own chat history"                    200 "${A[@]}" "$BASE/campaigns/$A_CAMP/messages"
expect "no token -> alice's chat history"                  401 "$BASE/campaigns/$A_CAMP/messages"

echo "GET /campaigns/{id}/turn"
expect "bob -> alice's turn status"                         404 "${B[@]}" "$BASE/campaigns/$A_CAMP/turn"
expect "alice -> her own turn status"                       200 "${A[@]}" "$BASE/campaigns/$A_CAMP/turn"
expect "no token -> alice's turn status"                    401 "$BASE/campaigns/$A_CAMP/turn"

echo "#1 POST /ai/action"
expect "bob -> alice's campaign + alice's character"       404 "${B[@]}" -X POST "$BASE/ai/action" \
  -d "{\"campaign_id\":\"$A_CAMP\",\"character_id\":\"$A_CHAR\",\"message\":\"hi\"}"
expect "bob -> alice's campaign + his own character"       404 "${B[@]}" -X POST "$BASE/ai/action" \
  -d "{\"campaign_id\":\"$A_CAMP\",\"character_id\":\"$B_CHAR\",\"message\":\"hi\"}"
expect "bob -> his campaign + alice's character"           404 "${B[@]}" -X POST "$BASE/ai/action" \
  -d "{\"campaign_id\":\"$B_CAMP\",\"character_id\":\"$A_CHAR\",\"message\":\"hi\"}"
expect "bob -> his campaign + combat not in it"            404 "${B[@]}" -X POST "$BASE/ai/action" \
  -d "{\"campaign_id\":\"$B_CAMP\",\"character_id\":\"$B_CHAR\",\"combat_id\":\"$FAKE_COMBAT\",\"message\":\"hi\"}"

echo
echo "alice character: $A_CHAR  (use for the manual prompt-injection test)"
if (( FAILS > 0 )); then echo "$FAILS check(s) FAILED"; exit 1; fi
echo "All checks passed."
