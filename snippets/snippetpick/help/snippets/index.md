---
title: Choose a snippet
order: 20
keywords: [snippets, stored commands, filter, placeholders, pattern]
screens: [snippets]
---
# Choose a snippet

The list shows each stored command with its name, the command and its tags. Type to filter: the list keeps the snippets whose name, command or tags contain what you typed, whatever the case. The arrow keys or the mouse mark one, enter or a double click takes it, and {back} clears the filter and, without one, closes the list.

A snippet that stands for a list of entries, written `{}`, is offered with the entries the tool handed over. If it has a pattern, only the entries whose name matches the pattern count, and without a match the snippet is not offered.

After you chose, the picker asks for the value of each name in double braces in the command, once for each name. {back} goes one step back. A snippet that asks first shows the finished line and waits for your answer.

The result is the command as a script with its arguments. No value is ever read as part of the command, and the picker runs nothing: the tool does.

A snippet whose pattern is invalid or whose placeholder stands in quotes, in a comment or in another place where its value would not stay apart is not offered, and the list counts them above the rows. A collection that cannot be read, or that a newer version wrote, shows the reason instead of the rows.

## In the shell

Where a tool offers the picker under the input line of the shell, it takes a few rows below the cursor and not the screen. What stood above stays as it was, and the rows are gone once you are done. The words you gave the tool are the start of the filter. A single hit is not taken by itself: it is marked, and enter takes it.

After the choice and the questions, the finished line stands there to edit, with the cursor where the entries go. Change it as in any text field. A line longer than the terminal wraps, and enter shows the rows still out of sight before it takes the line, so nothing is handed over that you have not seen whole. Enter hands the line to the tool, {back} ends without any line.
