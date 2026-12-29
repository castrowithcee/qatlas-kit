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

// fileType is the look of a file by the ending of its name, whatever its case.
func fileType(name string) fileKindLook {
	switch strings.TrimPrefix(strings.ToLower(path.Ext(name)), ".") {
	case "txt", "md", "markdown", "rst", "adoc", "tex", "rtf", "doc", "docx", "odt", "pages":
		return fileKindLook{"file-text", ElementBlue}
	case "pdf":
		return fileKindLook{"file-text", ElementRed}
	case "csv", "tsv", "xls", "xlsx", "xlsm", "ods", "numbers":
		return fileKindLook{"file-spreadsheet", ElementGreen}
	case "ppt", "pptx", "odp":
		return fileKindLook{"file", ElementOrange}
	case "png", "jpg", "jpeg", "gif", "webp", "svg", "bmp", "tif", "tiff", "heic", "avif", "ico":
		return fileKindLook{"photo", ElementViolet}
	case "mp3", "wav", "flac", "ogg", "opus", "m4a", "aac":
		return fileKindLook{"headset", ElementPink}
	case "mp4", "m4v", "mkv", "mov", "avi", "webm":
		return fileKindLook{"video", ElementPink}
	case "zip", "tar", "gz", "tgz", "bz2", "xz", "zst", "7z", "rar":
		return fileKindLook{"archive", ElementYellow}
	case "json", "yaml", "yml", "toml", "ini", "conf", "cfg", "env", "xml", "properties":
		return fileKindLook{"file-settings", ElementTurquoise}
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
