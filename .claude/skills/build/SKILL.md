---
name: build
disable-model-invocation: true
description: >
  When the user asks to build or implement a new feature, then use this skill.
---

# Build

Make sure the user gave you information on what to build exactly. If there are any ambiguities, ask the user questions to clarify these. 

## Subagents

You are to utilize subagents where possible to help parallelize the work. Subagents are allowed to use other subagents where necessary. 

For difficult tasks, use the Opus model.
For medium difficulty tasks, use Sonnet.
For simple tasks (linting, running and reviewing tests, and version control commands), use Haiku.