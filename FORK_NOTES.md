# Fork Notes

This repository is a personal fork of Wave Terminal with local workflow changes on top of upstream.

## Current Fork Changes

- Per-terminal experimental init script in the terminal `Advanced` menu.
- Improved terminal script modal guidance and sizing.
- Workspace import/export from Settings using portable JSON.
- `TODO.md` documents the next step for workspace create-or-replace support.

## Branch Strategy

- Keep upstream `main` as close as possible to the official project.
- Keep fork-specific work in `codex/*` branches until changes are ready.
- Rebase or merge from upstream deliberately to control when official changes enter the fork.

## Packaging Notes

Before installing this fork locally as a packaged app, avoid sharing identity and update channels with upstream:

- change `productName`
- change `build.appId`
- disable auto-update by default or point updates to a fork-owned feed

Relevant files:

- `package.json`
- `electron-builder.config.cjs`
- `pkg/wconfig/defaultconfig/settings.json`

## Intent

The goal of this fork is to preserve upstream compatibility where possible while keeping a small set of local productivity features on top.
