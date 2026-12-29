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

A command with `{}` gets the entries the tool handed over. If it has a pattern, only the entries whose name matches count, and without a match it is not offered.

For each name in double braces a page has a field, all of them one below the other. A default stands in it already. The comment and the choices below come from the entry, and any other value is as good. Click a choice, or press down, mark one with left and right and take it with enter. Above the fields stands the finished line, which changes as you type. A name in double braces there marks a value that is still empty.

Enter goes to the next field and takes the entry in the last one. Until then you can change every value. {back} leads to the list and keeps what you typed while the picker is open.

No value is ever read as part of a command, and the picker runs nothing: the tool does. An entry with an invalid pattern, or a placeholder in a place where its value would not stay apart, is not offered.

An entry marked "script missing" refers to a script its source no longer has. It cannot be used until the script is back or the snippet refers to another one. If you may change the snippet here, taking it opens the form, where you choose one of the scripts there are.

## New and changed snippets

If the tool offers it, New opens the form for a new snippet or script, and Edit opens it for the marked one. Both are buttons in a window and have a key each, which the overview of all actions names. After saving, the list marks the entry. For a snippet of others that you may not change, Edit makes your own version.

## Before it is used

Some entries ask every time and show the finished line. {back} leads from there to the values. If the tool runs the result at once, something written by others is shown in full before its first use and again after each change, with every script it runs. You can agree once you have seen all of it. Before that, the key for yes shows the next part.

## In the shell

Where a tool offers the picker under the input line of the shell, it takes a few rows there and leaves the screen above as it was. The words you gave the tool start the search. A single hit is only marked, and enter takes it.

All values stand on one page there too, one row each. Where the rows run out, only the current field shows its choices and its comment, and the page scrolls.

Some shells, such as zsh, read a comment in a typed line as code. A command with a quote, a bracket or a similar sign in a comment before a value is therefore not used there, since the value could be read as a command. Take the sign out of the comment, or put the comment after the last value.

The same holds for a `!` before a value, as in `"Done!"`, since such a shell may take it for an entry of its history. It also holds for one after a value that may repeat it, such as `!!`, and for a `^` at the beginning of a line. Put that text in single quotes, or a blank after the `!`.

The finished line then stands there to edit. If it is longer than the room, enter first shows the rows still out of sight. Enter hands the line to the tool, {back} ends without any line.
