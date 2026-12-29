---
title: "ADR-20261229-zjm: Driver modules declare public device models"
description: "The server reads public model names and artwork from enabled driver modules at startup."
date: 2026-12-29
status: proposed
supersedes: []
amends: [ADR-20261016-qrp]
tags:
  - adr
---
# ADR-20261229-zjm: Driver modules declare public device models

<!-- nav:related -->
> [!NOTE]
> Index: [decisions](README.md)

## rules

A driver module can reach a printer without a new server build. The page needs the same name and drawing for that printer as it would get from a built-in driver.

1. Amend rules 6 and 8 of ADR-20261016-qrp. At startup, include the models of enabled driver modules in the public device-model vocabulary. Skip modules the server holds off.
2. Read the recorded driver block once per qualified type that passes the install checks. Use the bare type name for the connector. Never publish instance names or settings. The models and refusals can reveal which driver types the operator installed.
3. Apply the same collision rules to all drivers together. Serve artwork only for accepted rows. The published reference and its version still cover the core rows alone.
4. Keep the catalogue until restart. A module can still start or stop while the server runs.

## enforcement

`make test-unit` runs `internal/app/modulemodels_test.go` against the vocabulary and artwork routes.

## rejected

| option | why not |
|---|---|
| Read models from a running module | A page still needs the drawing when the module cannot start. |
