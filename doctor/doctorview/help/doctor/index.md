---
title: Findings of the checks
order: 10
keywords: [doctor, findings, checks, severity, filter]
screens: [doctor]
---
# Findings of the checks

The list shows the result of every check, the most urgent first. The line under the counts says whether a run is under way or what the last repair did, and the panel under the list shows the details of the marked finding: its cause, the next step and the plan of a repair.

The mark in front of a finding tells its severity, and the word next to it says the same without colour:

- `✗` error (`x` in ASCII): a check found a fault or could not finish.
- `⚠` warning (`!` in ASCII): something is wrong, but it does not stop the work.
- `?` unchecked: the check did not run, and the details give the reason.
- `i` info: a note, nothing to do.
- `✓` ok (`+` in ASCII): the check found nothing.

Filter the list with {search}: type a severity, an area, a subject or an ID, and the list keeps the findings that match. {back} clears the filter.

Open the view from any area with the command line ({command}) and the command `doctor`.
