---
title: Snippet sources
order: 22
keywords: [snippets, sources, repository, connect, token, deploy key, host key, sync, conflict, disconnect, remove]
screens: [snippetmanage]
---
# Snippet sources

**Your snippets** are your own collection. It lies in a folder on this device, and connecting a private repository keeps it the same on all your devices. **More snippets** are further sources from other repositories. You can turn each on or off. A source the tool offers is off until you turn it on and cannot be removed.

## Connect

Connect a repository to your collection, or add one as a further source. Give its address, such as `https://example.com/team/snippets.git` or `git@example.com:team/snippets.git`, and for a further source a name for the list. While it runs you can cancel it. If it stops, it says why and what to do. Give up takes back what it began, Later leaves it in the list to finish.

## Access

If this device may not open the repository, or only read where you want to write, choose one of two ways:

- **Token**: typed into a masked field. It is kept on this device only, never in a repository, and works for every repository on that server which it may open.
- **Deploy key**: this device makes a key pair. Copy the public part into the repository, with write access if you want to write, then choose Check again. The private part stays on this device. It opens that one repository only.

## Server keys

For an unknown server the fingerprint of its key is shown. Compare it with what the server publishes and trust it only if both match. A key that changed is never trusted here. Find out why with the tools of ssh.

## Sync and conflicts

Sync now brings both sides to the same state. If a snippet changed on two devices, both versions stay, the second one with a number in its name. Delete the one you do not want.

## Disconnect and remove

Both ask first. Disconnect keeps your snippets, their history and the deploy key on this device, and the repository keeps them too. Remove deletes a further source from this device with its deploy key. Changes that were never sent are lost, so you are asked again. A token stays until you remove it in the list.

{back} goes back to the overview and then leaves the page.
