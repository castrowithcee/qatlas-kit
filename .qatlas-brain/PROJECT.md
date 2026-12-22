---
description: >
  What the kit is and is not, why its demo is no template, what an application chooses and adapts itself, how open
  questions are settled with the person it is built for, and when to read the rules for terminal interfaces.
type: policy
edit: locked
---

# Building an application on the kit

For everyone who plans or builds an application on this module, alone or with an agent. Read it before the
plan, not only before the code.

**If the application has a terminal user interface**, also read
[project/project-terminal.md](project/project-terminal.md) in full before the plan. It holds the fixed and the
suggested keys, the navigation, the help, the look of pages and texts, the questions to settle and a checklist.

## Purpose

The kit is a store of building blocks: an application takes the ones it needs, and a fix in the kit reaches it
with a version upgrade. The kit is not a framework, has no main program to extend and knows no application.
Names, texts, areas, actions, data and all domain logic come from the application.

## The demo is not a template

`cmd/tuidemo` shows blocks and their variants side by side so that people can compare them. Its structure
answers the question "what does the kit offer?", which no user of your application asks. Do not take over its
layout, its areas and its contents, which are named after building blocks. Only its fixed keys, header, footer and
settings page show the pattern for terminal interfaces.

To learn how a block is used, read its package documentation, not the source of the demo.

## Free to choose

No application needs every block. Pick from the package list in [README.md](../README.md); the options of a
block and their defaults are in its `doc.go`.

**A block that does not fit is adapted in your project, without waiting for the kit.** Set its options, add to it,
wrap it, replace it with one of your own or leave it out.

- **Not part of this choice** are the security checks of every block you use, the security standards a block
  brings, such as the encryption of the vault, and the meaning of the reserved keys.
- **The kit itself changes** only when a block should be able to do something that several applications need. How to
  ask for that is in [CONTRIBUTING.md](../CONTRIBUTING.md), "Requesting an extension".

## Texts and help on commands

- **Punctuation**, as a recommendation: no semicolons in texts for people, and no dashes or hyphens in their place. A
  statement of its own is a sentence of its own, because short sentences are understood at the first reading.
- **Help on commands** lives in `help <topic>` and the man page: short for people in the first, complete for agents and
  reference in the second.

## Settle with the person you build for

Go through the open questions with the person you build for: propose an answer and have it confirmed. Do not answer
them from the demo, and do not fill a gap silently. **Where an answer is missing, the default is mandatory.** Only
the person deviates from a default or a suggested key, never the agent on its own, and the project records the
deviation with its reason.

Every application settles who it is for and what this person does most often. *Default:* derive it from the
assignment and mark it as an assumption.

Before the first code, the answers are in the documentation of the project, each confirmed or marked as an
assumption. When you show the application, name what you built without an answer as a list of assumptions.
