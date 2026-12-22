# Agent notes

This repo is the Go API and CLI for the dashboard. The Angular UI lives in `dashboard-ui`.

## New features

Every time you add a new user-facing feature, also make it reachable the same way existing features are:

1. If the feature belongs in the interactive CLI, add a CLI command for it.
2. If the feature belongs in the web UI, add a command there and document it in the UI docs, Help, and `helpi`.
3. Keep command names and aliases consistent with the UI when both sides expose the same action.

Do not ship a feature that users can only reach by guessing a hidden path.
