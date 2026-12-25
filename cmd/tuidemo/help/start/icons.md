---
title: Icons and pictures
order: 3
keywords: [icons, pictures, logos, nerd font, symbols, animations]
screens: [overview/icons]
---
# Icons and pictures

Every icon is drawn in the best form the terminal has:

1. As a picture, where pictures are set to automatic in the settings and the terminal draws them with Kitty, iTerm2 or Sixel.
2. As a Nerd Font glyph, where the icon set of the settings is `nerdfont`. The program cannot detect the font.
3. As a plain symbol, where the icon set is `unicode`.

With the icon set `none` no icon shows in any form.

The first line of this tab names the form in force.

The `Kit icons` section lists every icon of the kit under its topic, with the name a program writes in code. {search} or a click on its button in the bar at the top narrows the list by name or topic. An icon without a symbol shows its name alone.

The symbols come in three sets, `outline`, `boxes` and `solid`. {set.symbols} steps through them for the whole program, and the settings hold the same value.

The `Logos` section shows logos in the colours of their brand where the terminal draws pictures. Elsewhere the name stands alone, with a Nerd Font behind its glyph where the font has one.

The `Animations` section compares signs of running work. They move only while the section is open.

Inside tmux, Sixel pictures need a terminal with Sixel that tmux knows as such.
