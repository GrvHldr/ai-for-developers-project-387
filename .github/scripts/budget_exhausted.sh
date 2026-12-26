#!/usr/bin/env bash
# Publish the limit_exhausted notice for a PR whose agent budget is spent.
#
# Runs only after budget_gate.sh reported allowed=false. Posts one
# conversation comment with the reason, the last processed SHA with its
# run logs, the rejecting run's logs and the "needs human" status, and
# adds the ready-for-human label. Re-runs on the same last SHA do not
# post the comment again. See REVIEW.md.
set -euo pipefail

: "${GH_REPO:?GH_REPO is required}"
: "${NUMBER:?NUMBER is required}"
: "${WORKFLOW:?WORKFLOW is required}"
: "${USED:?USED is required}"
: "${CAP:?CAP is required}"
: "${RUN_URL:?RUN_URL is required}"
LAST_SHA=${LAST_SHA:-}
LAST_RUN=${LAST_RUN:-}
LAST_ATTEMPT=${LAST_ATTEMPT:-}
HEAD_SHA=${HEAD_SHA:-}

MARKER='<!-- opencode-review-limit -->'
LABEL='ready-for-human'

# Skip the comment when the same last SHA was already reported: Re-runs
# and repeated commands after exhaustion then stay quiet.
already=$(gh api "repos/$GH_REPO/issues/$NUMBER/comments" --paginate \
  | jq -s --arg marker "$MARKER" --arg sha "$LAST_SHA" '
      [.[][] | .body
       | select(contains($marker))
       | select(if $sha == "" then true else contains($sha) end)]
      | length')

if [[ "$already" == "0" ]]; then
  body=$(mktemp)
  {
    printf '> *Опубликовано автоматически workflow %s; модель OpenCode не вызывалась.*\n' "$WORKFLOW"
    echo "$MARKER"
    echo '## Лимит запусков агента исчерпан'
    echo
    echo "- Причина: \`limit_exhausted\`"
    printf -- '- Использовано попыток: %s из %s\n' "$USED" "$CAP"
    if [[ -n "$LAST_SHA" ]]; then
      printf -- "- Последний обработанный агентом SHA: \`%s\`" "$LAST_SHA"
      if [[ -n "$LAST_RUN" ]]; then
        printf -- ' — [логи прогона](https://github.com/%s/actions/runs/%s/attempts/%s)' \
          "$GH_REPO" "$LAST_RUN" "${LAST_ATTEMPT:-1}"
      fi
      echo
    fi
    if [[ -n "$HEAD_SHA" && "$HEAD_SHA" != "$LAST_SHA" ]]; then
      printf -- "- Текущий head PR: \`%s\` — агентом не проверялся\n" "$HEAD_SHA"
    fi
    printf -- '- Логи этого прогона (модель не вызывалась): %s\n' "$RUN_URL"
    echo '- Статус: нужен человек'
    echo
    echo "Дальнейшие \`/oc\`-команды и прогоны ревью на этом PR не запускают агента."
    printf -- "Продлить бюджет может только человек — правка переменной \`AGENT_BUDGET_PR_%s\` в настройках Actions, см. \`REVIEW.md\`.\n" "$NUMBER"
  } >"$body"
  jq -n --rawfile body "$body" '{body: $body}' \
    | gh api "repos/$GH_REPO/issues/$NUMBER/comments" --input - >/dev/null
  rm -f "$body"
fi

# Adding an existing label succeeds, so this is safe to repeat.
printf '{"labels":["%s"]}' "$LABEL" \
  | gh api "repos/$GH_REPO/issues/$NUMBER/labels" --input - >/dev/null \
  || echo "::warning::Could not add the $LABEL label to #$NUMBER"
