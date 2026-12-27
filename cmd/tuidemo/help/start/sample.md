---
title: The sample list
order: 4
keywords: [sample, list, actions, keys, approve, start, delete]
screens: [overview/sample]
---
# The sample list

An invented list of watering jobs that shows how a tool feels: the standard keys and the suggested keys side by side, all in memory. The bar at the top and the action overview ({keys}) name only the actions that act on the marked entry now.

- Every entry: {new} adds one, {edit} changes its bed, {rename} its name, {copy} copies the name, {clone} duplicates it, {delete} deletes it after asking, {search} and {filter} narrow the list, {reload} reads it again.
- A ready or failed entry: {test} tries it out, {start} starts it. A failed entry also restarts with {restart}.
- A running entry: {stop} stops it, {restart} starts it again, {cancel} cancels the run. A run ends by itself.
- A proposal: {approve} approves it, {reject} rejects it. {approve.all} approves every open proposal. Both approvals ask first.
- {logs} opens the output of the entry.

The mark stays on its entry whatever changes in the list. After a delete it moves to the neighbour. The header, or the status bar at the bottom, shows what runs and what failed, and a click on it leads to the entry.
