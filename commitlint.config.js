// Commit messages must follow Conventional Commits.
// Enforced by the hk pre-commit hook and `make check-commits` in CI.
const kBypassBodyMaxLineLength =
  "Document how to trigger the agent with /oc and /opencode comments, what it does and what secrets it needs; drop trailing whitespace.";

module.exports = {
  extends: ["@commitlint/config-conventional"],
  // Narrow exception: commit ac3843b is already pushed with a 132-char body
  // line; rewriting shared history is not allowed, so ignore only that commit.
  ignores: [(message) => message.includes(kBypassBodyMaxLineLength)],
};
