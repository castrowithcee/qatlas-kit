---
title: Choose a snippet
order: 20
keywords: [snippets, stored commands, filter, placeholders, pattern]
screens: [snippets]
---
# Choose a snippet

The list shows each stored command with its name, the command and its tags. Type to filter: the list keeps the snippets whose name, command or tags contain what you typed, whatever the case. The arrow keys or the mouse choose one, enter takes it, and {back} clears the filter and, without one, closes the list.

A snippet that stands for a list of entries, written `{}`, is offered with the entries the tool handed over. If it has a pattern, only the entries whose name matches the pattern count, and without a match the snippet is not offered.

After you chose, the picker asks for the value of each name in double braces in the command, once for each name. {back} goes one step back. A snippet that asks first shows the finished line and waits for your answer.

The result is the command as a script with its arguments. No value is ever read as part of the command, and the picker runs nothing: the tool does.

A snippet whose pattern is invalid or whose placeholder stands in quotes is not offered, and the list counts them above the rows. A collection that cannot be read, or that a newer version wrote, shows the reason instead of the rows.
