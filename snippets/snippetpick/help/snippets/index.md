---
title: Choose a snippet
order: 20
keywords: [snippets, scripts, stored commands, sources, filter, placeholders, pattern]
screens: [snippets]
---
# Choose a snippet

The list shows your stored commands, texts and scripts first and then those of each other source. Behind the name stand the kind, the first line, the number of further lines such as `+2`, and the tags. What you used last is on top. Of the other sources only what you used before is listed, and a line above the rows says how many more the search finds.

Type to search in name, text and tags. The arrow keys or the mouse mark an entry, enter or a double click takes it, and {back} clears the search and, without one, closes the list.

## Filters

Below the search stand the filters for source, tag and system, as far as they change anything. Click one and choose a value, or press the key for the filters shown at the bottom, change the value with left and right or open the values with enter. "all" takes a filter back. The system is that of the target, and "all" also shows what is for other systems.

## Values and results

A command with `{}` gets the entries the tool handed over. If it has a pattern, only the entries whose name matches count, and without a match it is not offered. For each name in double braces the picker asks for a value. {back} goes one step back.

No value is ever read as part of a command, and the picker runs nothing: the tool does. An entry with an invalid pattern, or a placeholder in a place where its value would not stay apart, is not offered.

An entry marked "script missing" refers to a script its source no longer has. It cannot be used until the script is back or the snippet refers to another one.

## Before it is used

Some entries ask every time and show the finished line. If the tool runs the result at once, something written by others is shown in full before its first use and again after each change, with every script it runs. You can agree once you have seen all of it. Before that, the key for yes shows the next part.

## In the shell

Where a tool offers the picker under the input line of the shell, it takes a few rows there and leaves the screen above as it was. The words you gave the tool start the search. A single hit is only marked, and enter takes it.

The finished line then stands there to edit. If it is longer than the room, enter first shows the rows still out of sight. Enter hands the line to the tool, {back} ends without any line.
