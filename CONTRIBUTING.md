# Contributing to icloud-mcp

Please agree on the change before writing code. This is a small, read-only mail server, and not every feature request will fit its scope.

## Before you open a pull request

1. [Find or open an issue](https://github.com/mcphailtom/icloud-mcp/issues) in this repository. Describe the problem, your proposed change and how you would test it. If the issue already exists, comment to offer to work on it.
2. Wait for the repository owner to **assign the issue to you** and add **`approved-for-pr`**. Both must happen before you open the PR. Approval for another contributor or a different change does not count.
3. Keep the issue open. Put `Issue: #123` on the first line of the PR description, replacing `123` with your issue number. Describe what changed and which checks you ran.

This applies to all external PRs, including drafts and documentation changes. The automated check explains and closes PRs that do not meet the rule. If it cannot verify the metadata, it leaves the PR open for manual review. Approval to work on an issue is not approval to merge.

If you forgot the link but already had approval, fix the first line and reopen the PR. If you opened the PR before approval, please return to the issue and wait for approval before opening a new PR.

## Reporting a problem

You can report a bug without volunteering a fix. Include the steps, expected and actual behavior, and relevant versions. Use invented addresses and synthetic messages. Never post credentials, real mail, message headers, mailbox exports, or unredacted logs or screenshots.

## Testing

Follow the [development checks](README.md#development-notes). The mail tests use a local IMAP server and require no iCloud account. For changes to the contribution check, also run `node --test .github/scripts/contribution-policy.test.cjs` with Node.js 22 or newer. These tests use synthetic GitHub events and make no network requests.

Submit only work you have the right to contribute under the project's [MIT License](LICENSE).
