#!/usr/bin/env bash
# Budget gate for OpenCode agent runs in pull requests.
#
# One shared per-PR budget covers every started agent run in that PR:
# opencode-review on pull_request events and /oc commands (in the PR
# conversation, in a reply to the review summary and on review lines).
# A run consumes an attempt when it passes this gate, so a cancelled run,
# a timeout and a Re-run (a new run_attempt of the same run) consume too;
# a run cancelled while still queued never reaches the gate and consumes
# nothing. /oc on a plain issue is not budgeted.
#
# The counter is the repository Actions variable AGENT_BUDGET_PR_<N>:
#   {"used": K, "last": {"sha": "...", "run": ..., "attempt": ...,
#                        "workflow": "...", "event": "...", "at": "..."}}
# The cap is AGENT_BUDGET_DEFAULT (default 5). Only BUDGET_TOKEN
# (fine-grained PAT, Variables: read/write) can change variables; the
# tokens the agent sees have no Variables permission. See REVIEW.md.
#
# Outputs (GITHUB_OUTPUT): allowed=true|false, head_sha, and for the
# exhaustion notice used, cap, last_sha, last_run, last_attempt.
set -euo pipefail

: "${GH_REPO:?GH_REPO is required}"
: "${BUDGET_TOKEN:?BUDGET_TOKEN is required}"
: "${PR_NUMBER:?PR_NUMBER is required}"
: "${RUN_ID:?RUN_ID is required}"
: "${RUN_ATTEMPT:?RUN_ATTEMPT is required}"
: "${WORKFLOW:?WORKFLOW is required}"
: "${GITHUB_OUTPUT:?GITHUB_OUTPUT is required}"
EVENT=${EVENT:-}
IS_PR=${IS_PR:-true}
HEAD_SHA=${HEAD_SHA:-}

DEFAULT_CAP=5
API_URL="https://api.github.com/repos/$GH_REPO/actions/variables"
COUNTER_VAR="AGENT_BUDGET_PR_$PR_NUMBER"

if [[ "$IS_PR" != "true" ]]; then
  echo "allowed=true" >>"$GITHUB_OUTPUT"
  exit 0
fi

if [[ -z "$HEAD_SHA" ]]; then
  HEAD_SHA=$(gh pr view "$PR_NUMBER" --json headRefOid --jq .headRefOid)
fi
echo "head_sha=$HEAD_SHA" >>"$GITHUB_OUTPUT"

# api METHOD URL [JSON] -> HTTP_STATUS and BODY. Any transport error
# aborts the step: the gate fails closed and the model does not run.
api() {
  local method=$1 url=$2 data=${3:-}
  local response
  local args=(-sS -X "$method"
    -H "Authorization: Bearer $BUDGET_TOKEN"
    -H "Accept: application/vnd.github+json"
    -H "X-GitHub-Api-Version: 2022-11-28"
    -w $'\n%{http_code}')
  if [[ -n "$data" ]]; then
    args+=(-H "Content-Type: application/json" --data "$data")
  fi
  response=$(curl "${args[@]}" "$url")
  HTTP_STATUS=${response##*$'\n'}
  BODY=${response%$'\n'*}
}

# read_var NAME -> 0 found (BODY holds the JSON), 3 not found, 1 error.
read_var() {
  api GET "$API_URL/$1"
  case "$HTTP_STATUS" in
    200) return 0 ;;
    404) return 3 ;;
    *)
      echo "Variables API read failed for $1: HTTP $HTTP_STATUS: $BODY" >&2
      return 1
      ;;
  esac
}

cap=$DEFAULT_CAP
rc=0
read_var AGENT_BUDGET_DEFAULT || rc=$?
case "$rc" in
  0) cap=$(jq -r .value <<<"$BODY") ;;
  3) ;;
  *) exit 1 ;;
esac
if [[ ! "$cap" =~ ^[0-9]+$ ]]; then
  echo "AGENT_BUDGET_DEFAULT must be a non-negative integer, got: $cap" >&2
  exit 1
fi

write_exhausted() { # $1 used, $2 last JSON object
  {
    echo "allowed=false"
    echo "used=$1"
    echo "cap=$cap"
    echo "last_sha=$(jq -r '.sha // empty' <<<"$2")"
    echo "last_run=$(jq -r '.run // empty' <<<"$2")"
    echo "last_attempt=$(jq -r '.attempt // empty' <<<"$2")"
  } >>"$GITHUB_OUTPUT"
}

# Claim a slot: read the counter, write used+1 stamped with this run and
# attempt, then verify the stamp survived. The Variables API has no
# compare-and-swap, so a concurrent gate can overwrite a claim; the
# stamp check catches that and the loop re-reads the counter.
for _ in 1 2 3; do
  used=0
  last='{}'
  exists=0
  rc=0
  read_var "$COUNTER_VAR" || rc=$?
  case "$rc" in
    0)
      exists=1
      stored=$(jq -r .value <<<"$BODY")
      if ! jq -e \
        '(.used | type == "number" and . >= 0) and ((.last // {}) | type == "object")' \
        <<<"$stored" >/dev/null; then
        echo "$COUNTER_VAR is not valid budget JSON: $stored" >&2
        exit 1
      fi
      used=$(jq -r .used <<<"$stored")
      last=$(jq -c '.last // {}' <<<"$stored")
      ;;
    3) ;;
    *) exit 1 ;;
  esac

  if ((used >= cap)); then
    write_exhausted "$used" "$last"
    exit 0
  fi

  claim=$(jq -cn \
    --argjson used "$((used + 1))" \
    --arg sha "$HEAD_SHA" \
    --arg run "$RUN_ID" \
    --arg attempt "$RUN_ATTEMPT" \
    --arg workflow "$WORKFLOW" \
    --arg event "$EVENT" \
    --arg at "$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
    '{used: $used, last: {sha: $sha, run: ($run | tonumber),
      attempt: ($attempt | tonumber), workflow: $workflow,
      event: $event, at: $at}}')
  payload=$(jq -cn --arg name "$COUNTER_VAR" --arg value "$claim" \
    '{name: $name, value: $value}')

  if ((exists)); then
    api PATCH "$API_URL/$COUNTER_VAR" "$payload"
    if [[ "$HTTP_STATUS" != "204" ]]; then
      echo "Variables API update failed for $COUNTER_VAR: HTTP $HTTP_STATUS: $BODY" >&2
      exit 1
    fi
  else
    api POST "$API_URL" "$payload"
    case "$HTTP_STATUS" in
      201) ;;
      409 | 422)
        # Another run created the variable first; retry as an update.
        api PATCH "$API_URL/$COUNTER_VAR" "$payload"
        if [[ "$HTTP_STATUS" != "204" ]]; then
          echo "Variables API update failed for $COUNTER_VAR: HTTP $HTTP_STATUS: $BODY" >&2
          exit 1
        fi
        ;;
      *)
        echo "Variables API create failed for $COUNTER_VAR: HTTP $HTTP_STATUS: $BODY" >&2
        exit 1
        ;;
    esac
  fi

  api GET "$API_URL/$COUNTER_VAR"
  if [[ "$HTTP_STATUS" != "200" ]]; then
    echo "Variables API verify failed for $COUNTER_VAR: HTTP $HTTP_STATUS: $BODY" >&2
    exit 1
  fi
  stored=$(jq -r .value <<<"$BODY")
  if jq -e --arg run "$RUN_ID" --arg attempt "$RUN_ATTEMPT" \
    '.last.run == ($run | tonumber) and .last.attempt == ($attempt | tonumber)' \
    <<<"$stored" >/dev/null; then
    {
      echo "allowed=true"
      echo "used=$(jq -r .used <<<"$stored")"
      echo "cap=$cap"
    } >>"$GITHUB_OUTPUT"
    exit 0
  fi
done

echo "Could not claim a budget attempt for PR $PR_NUMBER after 3 tries; refusing to run the model." >&2
exit 1
