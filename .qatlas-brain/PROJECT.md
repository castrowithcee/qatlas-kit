---
description: >
  What the kit is and is not, why its demo is no template, which keys and places are fixed in every terminal
  interface built on it, what an application chooses and shapes itself, and what to settle before building one.
type: policy
edit: locked
---

# Building an application on the kit

For everyone who plans or builds an application on this module, alone or with an agent. Read it before the
plan, not only before the code.

## Purpose

The kit is a store of building blocks: an application takes the ones it needs, and a fix in the kit reaches it
with a version upgrade. The kit is not a framework, has no main program to extend and knows no application.
Names, texts, areas, actions, data and all domain logic come from the application.

## The demo is not a template

`cmd/tuidemo` shows blocks and their variants side by side so that people can compare them. Its structure
answers the question "what does the kit offer?", which no user of your application asks. Do not take over its
layout, its areas and its contents, which are named after building blocks.

The fixed keys, the header, the footer and the settings page of the demo follow this file, so that trying it
shows the pattern: its header stands empty unless work runs, and theme, language, icons, images, mouse, form
of the navigation, usage line and footer are fields of its settings page, with commands but no keys.

To learn how a block is used, read its package documentation, not the source of the demo.

## Fixed in every terminal interface

These points are the same in every application with a terminal user interface, so that a person who knows one
finds their way in the next.

| Key | Meaning |
| --- | --- |
| `?` | Help |
| `k` | Action overview: a dialog over the screen with the actions possible on the current page and those that work everywhere |
| `:` | Command line |
| `m` | Menu: opens the overview of all areas, in every form of the navigation |
| `esc` | Back |
| `q` | Quit |

- `tui.StandardActions` defines these and further standard actions, such as save, search, new, edit and delete.
  Their keys are reserved for their meaning. Use those whose action your application has and leave out the
  others, but never put another action on their keys.
- Theme, language, mouse and icons are changed on a settings page and nowhere else: no key of their own, no
  place in the header. Where the page lives is your choice, as a main area or as a page beside the settings of
  your domain. Package `uiprefs` loads and saves the values, and its `Settings` gives the form fields of the page
  with their texts.
- The footer shows only actions of the current page and the fixed keys.

Everything below is a choice of the application.

## Free to choose

No application needs every block. Pick from the package list in [README.md](../README.md); the options of a
block and their defaults are in its `doc.go`.

## The face of your application

What sets your application apart from the demo and from other applications. The examples are invented.

- **Areas** are named after the tasks or things of its users, never after building blocks, and an area without a
  function does not appear. A tool for a beekeeper has "Hives", "Harvest" and "Treatments", not "Lists" and
  "Forms".
- **The start page** shows what matters now, and every line leads to its place. "2 hives due for inspection"
  opens the list of these two hives.
- **The header** shows only states its user must react to, such as locked, running or failed, and nothing when
  there is none. "Scale offline" appears when the scale stops reporting and goes when it is back. Logo and name
  are your own.
- **An action of your own** gets a free letter from its name and keeps it on every page. "Weigh" is `w`
  wherever a hive can be weighed.
- **Possibilities, not duties:** themes of your own, a form of the navigation the user can choose, a usage line,
  an action bar, a third level of the navigation. The beekeeper's tool has three areas and needs none of them.
- **Empty states and errors** name the next step. "No hives yet. Press n to add the first one." instead of
  "No data".

## Settle before building

Go through these questions with the person you build for. Do not answer them from the demo, and do not fill a
gap silently: propose an answer and have it confirmed.

1. Who is the application for, and what does this person do most often?
2. Which areas are there, in which order? What is the start page? Is there an overview, and what does it show?
3. Which pages lie below the areas? Which form does the navigation have? Do digit keys open the areas?
4. Which states does the header show?
5. Which actions does each page have, and on which keys? Which commands does `:` offer?
6. Which settings belong to the device, to the application and to a single object, and where does each live?
