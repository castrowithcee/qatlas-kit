package pdf

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestEveryComponentHasItsLicenseText compares the table of what is compiled into the module with the license file.
func TestEveryComponentHasItsLicenseText(t *testing.T) {
	read := func(name string) string {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		return strings.ReplaceAll(string(data), "\r\n", "\n")
	}
	_, table, ok := strings.Cut(read("../THIRD_PARTY_NOTICES.md"), "(pdf/PDFIUM_LICENSES.txt)")
	if !ok {
		t.Fatal("the notices do not name the license file")
	}
	table, _, _ = strings.Cut(table, "\n## ")
	_, table, _ = strings.Cut(table, "| --- |")
	var listed []string
	for _, row := range regexp.MustCompile(`(?m)^\| ([^|]+) \|`).FindAllStringSubmatch(table, -1) {
		listed = append(listed, regexp.MustCompile(`, | and `).Split(row[1], -1)...)
	}
	var texts []string
	for _, head := range regexp.MustCompile(`(?m)^={80}\nComponent: (.+)\nSource: https://.+\n={80}\n`).FindAllStringSubmatch(read("PDFIUM_LICENSES.txt"), -1) {
		texts = append(texts, head[1])
	}
	slices.Sort(listed)
	slices.Sort(texts)
	if texts = slices.Compact(texts); len(listed) < 15 || !slices.Equal(listed, texts) {
		t.Errorf("components %q\nlicense texts %q", listed, texts)
	}
}
