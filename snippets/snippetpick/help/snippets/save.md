---
title: Write or change a snippet
order: 21
keywords: [snippets, scripts, new, edit, save, name, tags, variables, choices, shell, bash, zsh, syntax error, pattern, key, own version, password]
screens: [snippets/save]
---
# Write or change a snippet

Give it a name, choose the kind and type the text, which may have several lines. A command runs in a shell, a text is only handed over, and a script is a file with content and arguments. Tags help you find the entry later. Those you already use are suggested, and enter or a comma adds one.

Press {save} or click Save to write it. Enter never saves. What is wrong stands at its field, and nothing is written until it is right. {back} leads back to the list, and if you changed something it asks first.

## Variables

Type a name such as `who` in double braces, and the form shows a part for it at once. The comment or example stands below the field when the snippet is used, the default stands in it already, and the choices are offered beside any other value. Take the name out of the text and the part goes away. Type it again and your input is back, as long as the form is open. In a script the names stand in the arguments, not in the content.

The name may stand with or without quotes, and with text around it. If you copy a finished command, replace only the value and leave the quotes as they are. All of these work:

- `echo {{Version}}`
- `echo "{{Version}}"`
- `curl -O 'https://example.com/{{Version}}/file'`

The program always gets exactly the value, whatever it holds. If the program itself runs its text as a command, as `sh -c`, `ssh` and `eval` do, it does so with a value in that text too. With `sh -c` give the value as an argument of its own: `sh -c 'rm -- "$1"' sh {{File}}`.

`{}` stands for the entries the tool hands over, such as selected files. It stands without quotes, since each entry gets its own.

A shell may read a comment in a typed line as code, and take a `!` beside a value for an entry of its history. The form warns in both cases. You can still save it, but it is not used in the input line of a shell.

If the command has a syntax error for the chosen shell, the form says in which line and at which character. If only bash or zsh reads it, the form says which one to choose under Shell. You can save in both cases. Commands for PowerShell and very long ones are not checked.

In PowerShell a name directly beside another one, beside quotes or after a word such as `:text` needs one pair of quotes around all of it, as in `"{{Name}}{{Version}}"`. The same holds in sh, bash and zsh for a name directly after `$$`. Without them the snippet cannot be saved.

## Where it shows

Without a system ticked the entry is offered for every system. Shell is the shell a command is written for. Choose General (sh) for one that runs in sh, bash and zsh, and bash or zsh for one that only this shell reads. A command for PowerShell is offered only where PowerShell runs, every other one only where sh, bash or zsh does. Under More there is a pattern for file names such as `*.log`, so the snippet is offered only where an entry matches it, the question before each use, and in some tools a key.

## Save in and your own version

If you may write into several sources, Save in chooses one. Your own is chosen first. Everyone who uses a shared source gets what you save there.

If you change an entry of others that you may not write to, saving makes your own version. It takes the place of the original in your list, and the original stays as it is. If it runs scripts of the other source, the form names them: choose scripts of your own, or edit those scripts first, which makes your own version of each.

## Scripts

File is the place below the folder of the scripts, such as `backup/notes.sh`. A name in use is refused, and the file there stays. If you change the file name of an existing script, every snippet of the same source that uses it is changed too. The content of a script that is not text is not shown and stays as it is.

If a snippet refers to a script that is gone, the form warns and lets you choose one of those there are.

## Before anything is lost

What looks like a password or a token is asked about before it is saved, since it would stand readable in the file. Write the name `token` in double braces in its place, and it is asked for each time.

If the file changed since you opened it, nothing is written and your input stays. The form then shows what is new and what you both changed. Look at it and save again. If only a part of a script could be saved, the form says so, and saving again finishes it.

What the form does not show, such as comments in the file, stays as it is.
