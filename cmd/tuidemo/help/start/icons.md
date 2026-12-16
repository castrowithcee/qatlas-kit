---
title: Icons and images
order: 3
keywords: [icons, images, logos, nerd font, symbols, animations]
screens: [overview/icons]
---
# Icons and images

Every icon is drawn in the best form the terminal has:

1. As an image, where images are switched on in the settings and the terminal draws them with Kitty, iTerm2 or Sixel.
2. As a Nerd Font glyph, where the icon set of the settings is `nerdfont`. The program cannot detect the font.
3. As a plain symbol, where the icon set is `unicode`, and not at all with `none`.

The first line of this tab names the form in force.

The symbols come in three sets, `outline`, `boxes` and `solid`. {set.symbols} steps through them for the whole program, and the settings hold the same value.

The `Logos` section shows logos in the colours of their brand where the terminal draws images. Elsewhere the name stands alone, with a Nerd Font behind its glyph where the font has one.

The `Animations` section compares signs of running work. They move only while the section is open.

Inside tmux, Sixel images need a terminal with Sixel that tmux knows as such.
