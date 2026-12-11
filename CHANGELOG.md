# Changelog — kayiik/llm-translate

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

This file was created on 2026-12-07 and backfilled from the commit history
and the GitHub release records. Release dates below are the GitHub release
publication dates.

## [Unreleased]

### Fixed

- Releases are now published by a tag-triggered workflow instead of by
  hand: it validates the tag (strict semver, main head or a resumable
  staged draft, not retracted, newer than the latest published
  release, CHANGELOG section present), runs CI, then stages and
  publishes the release with the CHANGELOG section as notes. CI also
  runs semantic workflow-wiring checks with self-tests against the
  pre-fix shapes from the family release failures. No library
  behaviour change.

### Changed

- CI builds and tests with Go 1.27.5 (family standard, #10), fixing
  the reachable standard-library vulnerability GO-2026-7038
  (`encoding/json`) reported by `govulncheck` under Go 1.27.4.

## [0.0.10] - 2026-12-10

### Fixed

- Assess Chat `reasoning_details` as known opaque provider metadata on the
  Messages→Chat and Responses→Chat response phases (conforming entries
  only: an object whose `data`, when present, is a string; a non-list
  value, a non-object entry, or a non-string `data` blob stays unknown
  and fails closed), so `POST /v1/messages` via Kilo's
  `meta/muse-ember-1.1:free` — which returns `reasoning_details` entries
  carrying an encrypted opaque blob on ordinary replies — no longer fails
  with `translation would lose
  choices.0.message.reasoning_details.N.data`. The blob carries no
  content, tool, schema, billing, or replay semantics for a response
  being converted into Anthropic or Responses shape and is dropped by
  both conversions with the advisory loss already reported at the
  `reasoning_details` path. The streaming assessment is unchanged: an
  encrypted blob on a delta is still a material loss there.

### Changed

- CI builds and tests with Go 1.27.4 (family standard, #8). This change
  merged after the v0.0.9 tag and was previously unrecorded here; the
  header claim that there was no unreleased code on `main` was stale.

## [0.0.9] - 2026-12-09

### Fixed

- Assess Pollinations' top-level `user_tier` caller-tier marker on Chat
  responses as known display metadata for the Messages→Chat and
  Responses→Chat response phases (string values only; a non-string value
  stays unknown), so `POST /v1/messages` via `pollinations/openai-fast`
  no longer fails with `response_semantics_unassessed at user_tier`. The
  marker carries no content, tool, schema, billing, or replay semantics
  and is dropped by both conversions.

- Stop emitting `"tool_calls": null` on text-only assistant messages in
  the Messages→Chat request conversion: the key is now added only when
  the message carries at least one valid `tool_use` block. Strict
  backends (Beam serving `reflection/beam-contributor`) reject a null
  `tool_calls` with 400 `param=messages.2.tool_calls`, which broke every
  resumed multi-turn Messages session (Claude four-turn 2/3/4).

## [0.0.8] - 2026-12-08

### Added

- This CHANGELOG, backfilled from commit history and release records
  (v0.0.1–v0.0.7), including the note on the retracted tags below.

### Fixed

- Assess Kilo's top-level `generationId` router tracking identifier on Chat
  responses as known display metadata for the Messages→Chat and
  Responses→Chat response phases (string values only; a non-string value
  stays unknown), so `POST /v1/messages` via Kilo's `kilo-auto/free` router
  no longer fails with `response_semantics_unassessed at generationId` when
  the router serves `reflection/beam-contributor`. The identifier carries no
  content, tool, schema, billing, or replay semantics and is dropped by
  both conversions.

## [0.0.7] - 2026-11-02

Formatting-only patch; no behaviour change.

### Fixed

- Formatted `responses_stream.go` for CI (`397b654` "Format Responses bridge
  for CI"). This is the `v0.0.7` tag itself; the CI run on the `v0.0.6`
  commit had failed, and this change restored a green run.

## [0.0.6] - 2026-11-02

### Added

- Response-phase qualification: qualify final-answer Chat display and
  response metadata (`1a803a8`, with `response_phase_qualification_test.go`).

### Changed

- Assessment and compatibility refinements (`assessment.go`,
  `compatibility_conversions.go`, `responses_stream.go`,
  `responses_chat_stream.go`).

## [0.0.5] - 2026-11-02

### Fixed

- Preserve late source input usage in observed streams (`ccaac2d`,
  `observed_stream.go`).

## [0.0.4] - 2026-10-23

### Added

- Assess observed Chat response annotations (`62d7717`, #4), building on
  the staging merge `1611726` (PR #3).

## [0.0.3] - 2026-10-23

The largest release so far: fidelity assessment, observed streams and usage
observation, structured output, and the bounded realtime audio mapping.

### Added

- Conversion fidelity assessment (`AssessConversion`, `assessment.go`),
  reporting via `vendor_losses.go` (already present since v0.0.1).
- Observed streams and usage observation (`observed_stream.go`,
  `usage_observation.go`, `usage_details.go`) with exact integer handling.
- Structured-output mapping (`structured_output.go`, `response_format.go`).
- OpenAI Responses streaming (`responses_stream.go`,
  `responses_chat_stream.go`).
- Bounded OpenAI to Gemini realtime audio mapping (`realtime/`).
- Media/file input preservation across compatible request conversions
  (`media_input.go`).
- Expanded README documentation of the new surfaces.

## [0.0.2] - 2026-10-12

### Added

- Carry `response_format` as Responses `text.format` (`6c2eb37`, #2).

### Changed

- Retracted `v0.4.0` and `v0.4.1` (`f9beb04`, PR #1): those versions were
  tagged by mistake while the repository was being set up; `v0.0.1` is the
  first release. See "Retracted versions" below.

## [0.0.1] - 2026-10-09

### Added

- Initial release: zero-dependency Go library for translating between LLM
  provider wire formats, with no HTTP, server, database, auth, or logging.
- Anthropic Messages ↔ OpenAI Chat (`anthropic.go`, `stream.go`).
- OpenAI Chat ↔ OpenAI Responses (`responses.go`, `response_format.go`).
- Typed wire codecs (`wire/`).
- Fidelity/usage groundwork (`compatibility.go`, `vendor_losses.go`) and
  golden tests under `testdata/golden/`.

## Retracted versions

- `v0.4.0` / `v0.4.1` were tagged by mistake during repository setup and are
  retracted in `go.mod` ("Tagged by mistake while the repository was set up;
  v0.0.1 is the first release"), so Go tooling will not select them.
- The `v0.4.0` tag no longer exists on the remote. The `v0.4.1` tag still
  exists and points at the retract commit itself (`f9beb04`); it is left in
  place deliberately — deleting it would not remove it from the Go module
  proxy cache, and the retract already blocks selection.
- No dependent references either version: `llmgw-core` pins `v0.0.5`,
  `llm-gateway` pins `v0.0.7`, and `llmgw-extension` pins `v0.0.7`. The
  gateway's `.github/dependabot.yml` additionally ignores `= v0.4.0` and
  `= v0.4.1` for this module, so Dependabot will never propose them.

## The 0.0.5 → 0.0.7 path

- `0.0.5` preserved late source input usage in observed streams.
- `0.0.6` added response-phase qualification for final-answer Chat display
  and response metadata, plus assessment/compatibility refinements.
- `0.0.7` is a formatting-only patch (`responses_stream.go`, for CI) on top
  of `0.0.6`, with no behaviour change.

[Unreleased]: https://github.com/kayiik/llm-translate/compare/v0.0.8...HEAD
[0.0.8]: https://github.com/kayiik/llm-translate/compare/v0.0.7...v0.0.8
[0.0.7]: https://github.com/kayiik/llm-translate/compare/v0.0.6...v0.0.7
[0.0.6]: https://github.com/kayiik/llm-translate/compare/v0.0.5...v0.0.6
[0.0.5]: https://github.com/kayiik/llm-translate/compare/v0.0.4...v0.0.5
[0.0.4]: https://github.com/kayiik/llm-translate/compare/v0.0.3...v0.0.4
[0.0.3]: https://github.com/kayiik/llm-translate/compare/v0.0.2...v0.0.3
[0.0.2]: https://github.com/kayiik/llm-translate/compare/v0.0.1...v0.0.2
[0.0.1]: https://github.com/kayiik/llm-translate/releases/tag/v0.0.1
