package tui

import (
	"path"
	"strings"
)

// fileKindLook is the icon and the element colour of a type of file.
type fileKindLook struct {
	icon  IconName
	color ElementColor
}

// fileTypes are the looks by the endings of a name, each between two blanks.
var fileTypes = []struct {
	endings string
	look    fileKindLook
}{
	{" txt md markdown rst adoc tex rtf doc docx odt pages ", fileKindLook{"file-text", ElementBlue}},
	{" pdf ", fileKindLook{"file-text", ElementRed}},
	{" csv tsv xls xlsx xlsm ods numbers ", fileKindLook{"file-spreadsheet", ElementGreen}},
	{" ppt pptx odp ", fileKindLook{"file", ElementOrange}},
	{" png jpg jpeg gif webp svg bmp tif tiff heic avif ico ", fileKindLook{"photo", ElementViolet}},
	{" mp3 wav flac ogg opus m4a aac ", fileKindLook{"headset", ElementPink}},
	{" mp4 m4v mkv mov avi webm ", fileKindLook{"video", ElementPink}},
	{" zip tar gz tgz bz2 xz zst 7z rar ", fileKindLook{"archive", ElementYellow}},
	{" json yaml yml toml ini conf cfg env xml properties ", fileKindLook{"file-settings", ElementTurquoise}},
}

// fileType is the look of a file by the ending of its name, whatever its case.
func fileType(name string) fileKindLook {
	ending := " " + strings.TrimPrefix(strings.ToLower(path.Ext(name)), ".") + " "
	for _, t := range fileTypes {
		if strings.Contains(t.endings, ending) {
			return t.look
		}
	}
	return fileKindLook{"file", ElementPlain}
}

// FileTypeColor is the element colour of the icon of an entry by its type: blue for folders and text documents, red
// for PDF, green for tables, orange for presentations, violet for pictures, pink for sound and video, yellow for
// archives, turquoise for configuration and ElementPlain for everything else. The type is the ending of the name,
// whatever its case.
func FileTypeColor(e FileEntry) ElementColor {
	if e.isFolder() {
		return ElementBlue
	}
	return fileType(e.Name).color
}

func (b *FileBrowser) iconColor(e FileEntry) ElementColor {
	if b.spec.IconColor != nil {
		return b.spec.IconColor(e)
	}
	return FileTypeColor(e)
}

// typeIcon gives the row of an entry outside the tree its icon by type.
func (b *FileBrowser) typeIcon(item *ListItem, e FileEntry) {
	if !b.spec.PlainIcons {
		item.IconName, item.IconColor = b.icon(e, false), b.iconColor(e)
	}
}
