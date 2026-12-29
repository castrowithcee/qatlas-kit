// Package hostusage turns a hostmetrics.Snapshot into the values of the usage line of tui.FrameSpec. It lives
// beside tui, not in it, so a TUI that draws no host load does not link the measurement code (file system and
// network sources, the GPU program runner) of hostmetrics.
//
// Values draws CPU, RAM, swap, the fullest file system and the busiest GPU as a percentage, and the network
// as the rate of received and sent bytes with a unit, such as "↓1.2M ↑80K" ("v1.2M ^80K" in ASCII). A value
// whose measurement is not available is left out, and so is swap on a host without swap. The values stand
// in the order CPU, RAM, swap, disk, GPU, network; where the line is narrow they give way in the order swap,
// disk, GPU, network, RAM, so CPU stays longest. Each has a fixed width, so the line does not move as the
// numbers change. The labels are the English abbreviations CPU, RAM, Swap, Disk, GPU and Net.
//
// For the card of all values, UsageValue.Card says more than the line: RAM, swap, the file system and the busiest
// GPU add the used and the whole amount of their memory in units of 1024, the file system its path too, and the
// network writes its units in full.
//
// The package keeps no state and starts no timer: the application samples and calls Values on its own tick.
//
// # Always enforced
//
// A threshold outside 0 to 100 or a failure threshold below the warning threshold makes Values return an
// error and no values. Percentages are rounded to whole numbers for display and compared unrounded.
//
// # Options
//
//   - Options.Warn: the percentage from which a value is marked as a warning. Default: 80.
//   - Options.Fail: the percentage from which a value is marked as a failure. Default: 95.
//   - Options.Charset: the character set of the network arrows and of the separator on the card. Default: ASCII,
//     the safe set.
//   - Options.Text: the translator of the words of the card. Default: nil, English.
package hostusage
