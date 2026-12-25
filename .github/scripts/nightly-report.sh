#!/usr/bin/env bash
# Name every check that did not pass. A check counts as passed only if its job
# left DIR/check-NAME/passed, so a job that timed out or lost its runner is a failure.
#
# usage: nightly-report.sh CHECKS_JSON DIR
set -euo pipefail

total=$(jq -er 'arrays | length | select(. > 0)' <<<"$1") || {
  echo "::error::no list of checks: the plan job failed"
  exit 1
}
failed=()
while read -r c; do
  [ -e "$2/check-$c/passed" ] || failed+=("$c")
done < <(jq -r '.[]' <<<"$1")

summary=${GITHUB_STEP_SUMMARY:-/dev/null}
if [ ${#failed[@]} -eq 0 ]; then
  echo "All $total checks passed." | tee -a "$summary"
  exit 0
fi
echo "FAILED CHECKS (${#failed[@]} of $total):" | tee -a "$summary"
printf -- '- %s\n' "${failed[@]}" | tee -a "$summary"
echo "::error::failed checks: ${failed[*]}"
exit 1
