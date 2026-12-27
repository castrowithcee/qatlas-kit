// Package snippetlist makes one list of the snippets and scripts of every source in a folder of package snippetsync:
// what a person sees first, what a search and filters leave, what was used last, and which entry of a source of others
// needs a confirmation before it runs. It asks and draws nothing, and it never runs a command.
//
// New takes the folder, Load reads it, and Collection.View answers one search with its filters. Used remembers that an
// entry ran, Confirm that a person agreed to it, and Check says right before a run whether to ask.
//
// # Entries
//
// Every snippet and every script of a source that the list has on is an entry, under the source and its ID, which for
// a script is its path. A source that is off takes no part, also with its replacements. A source that cannot be read
// gives no entry, and Collection.Sources says why.
//
// An entry of an own source with replaces stands in for the entry <source>/<id> of a source that is not own: that one
// is not listed and not counted, whatever the filters say. A snippet replaces a snippet, a script a script. Capital
// letters make no difference. A replaces in a source of others, or one that names an own entry, does nothing.
//
// # Language
//
// SetLanguage gives the entries in one language, as package snippets chooses it from the translations of each. The order
// by name follows the names shown. Source.Contents keeps what the files hold, which is what an application changes. A
// translation is part of the content that a confirmation belongs to.
//
// # Order, search and filters
//
// A View has two sections. Own holds the entries of the own sources, the ones used last first and then the others by
// name. Others holds those of the other sources in the same way, where entries that were never used come by the order
// of their sources and then by name. Without a search Others holds only the used ones, and Rest counts the others. A
// filter for a source or a tag asks for entries as a search does, so with one Others holds them all.
//
// A search finds its text, without regard to capital letters, in the name, the text or one of the tags of an entry, and
// in the name before the translation. In place of the text a script has its path and its args, as the content of the
// file is not searched.
//
// The filters are the source, a tag, the system and the shell of the target. An empty value filters nothing, so with an
// unknown system nothing is left out for it. The system is one of the OS values of package snippets. An entry without
// a list of systems fits all of them, and a text and a script fit every shell. Hidden counts what the search finds and
// the filters leave out. So Own, Others, Rest and Hidden together are everything the search finds.
//
// # Confirmation
//
// An entry of a source that is not own needs a confirmation before it runs, until a person confirmed this content. The
// confirmation belongs to the source, the ID, the file of the snippet and each script it refers to with its metadata,
// so a change of any of them, also of a comment, ends it. An entry whose script is missing or has damaged metadata, or
// whose references cannot be read, is never confirmed. Confirm records the content of the entry as it was loaded, which
// is what the person saw, and not what lies in the file by then.
//
// List.Source gives a source by its name for an application that changes one, such as a form. Load again after a change.
//
// Call Check right before a run. It reads the source again and returns snippets.ErrChanged if the entry is not what was
// loaded, so load again and show it anew. It asks for a confirm: true of the entry every time, and for an unconfirmed
// content of others. Scripts gives the content of every script an entry runs, as it was loaded, for the person who is to
// see it.
//
// # What is remembered
//
// Use and confirmations of this device lie in usage.json in the folder local beside the sources, which every program
// shares. It holds names of sources and entries, times and hashes of contents, never a value. Its format has a version.
// A file that is damaged counts as empty: everything of others is unconfirmed, and Collection.Err says why. The next
// change starts it anew and keeps the damaged one in the folder local/backups. A file of a newer version is never
// written, counts as empty too, and Used and Confirm return a *snippets.NewerError. Entries stay usable in every case.
//
// # Secrets
//
// LooksSecret says whether a text seems to hold a password or a token, so an application can warn before it stores it.
// It is a guess from the form of the text: it misses secrets and may take something else for one.
//
// # Always enforced
//
// An entry of a source that is not own is unconfirmed unless the remembered hash is that of its whole content. Where
// something cannot be read or is in doubt, a person is asked. The file of use is written atomically, under a lock that
// all programs share, readable by the current user only, and holds at most 4000 entries. The ones that were neither
// used nor confirmed for the longest time are forgotten first. No value of a placeholder is taken or stored.
//
// # Options
//
//   - List.SetLanguage: the language of the entries. Default: empty, each entry as its file has it.
package snippetlist
