package launchd

import (
	"strings"
	"testing"
)

var example = Daemon{Program: "tool", Service: "tool-worker", Args: []string{"serve", "--name", "a & <b>"}}

func TestPathsAndEntry(t *testing.T) {
	if got := PlistEntry("tool-worker"); got != "Library/LaunchDaemons/tool-worker.plist" {
		t.Fatalf("PlistEntry = %q", got)
	}
	want := Paths{
		Program: "/usr/local/bin/tool",
		Plist:   "/Library/LaunchDaemons/tool-worker.plist",
		Config:  "/etc/tool-worker",
		State:   "/var/db/tool-worker",
	}
	if got := ServicePaths("tool", "tool-worker"); got != want {
		t.Fatalf("ServicePaths = %+v, want %+v", got, want)
	}
	if got := ServicePaths("tool", ""); got.Plist != "/Library/LaunchDaemons/tool.plist" || got.State != "/var/db/tool" {
		t.Fatalf("ServicePaths without service = %+v", got)
	}
}

func TestPlistPassesValidation(t *testing.T) {
	for _, d := range []Daemon{example, {Program: "tool"}} {
		plist, err := Plist(d)
		if err != nil {
			t.Fatal(err)
		}
		if err := ValidatePlist(plist, d); err != nil {
			t.Fatalf("%+v: %v\n%s", d, err, plist)
		}
	}
	plist, _ := Plist(example)
	for _, want := range []string{
		"<string>tool-worker</string>", "<string>/usr/local/bin/tool</string>", "<string>a &amp; &lt;b&gt;</string>",
		"<key>UserName</key>\n\t<string>_tool-worker</string>", "<key>GroupName</key>\n\t<string>_tool-worker</string>",
		"<string>/var/db/tool-worker</string>",
	} {
		if !strings.Contains(string(plist), want) {
			t.Fatalf("plist lacks %q:\n%s", want, plist)
		}
	}
}

func TestInvalidDaemonIsRejected(t *testing.T) {
	for _, d := range []Daemon{
		{Program: ""}, {Program: "Tool"}, {Program: "../tool"}, {Program: "tool", Service: "root"},
		{Program: "tool", Service: "wheel"}, {Program: "admin"}, {Program: "tool", Service: "tool worker"},
		{Program: "tool", Args: []string{"line\nbreak"}}, {Program: "tool", Args: []string{"nul\x00"}},
		{Program: "tool", Args: []string{"\xff"}},
	} {
		if _, err := Plist(d); err == nil {
			t.Errorf("Plist accepted %+v", d)
		}
		if err := ValidatePlist([]byte(validPlist(t)), d); err == nil {
			t.Errorf("ValidatePlist accepted %+v", d)
		}
	}
}

func validPlist(t *testing.T) string {
	t.Helper()
	plist, err := Plist(example)
	if err != nil {
		t.Fatal(err)
	}
	return string(plist)
}

func TestValidatePlistRejects(t *testing.T) {
	valid := validPlist(t)
	user := "<key>UserName</key>\n\t<string>_tool-worker</string>\n"
	header := valid[:strings.Index(valid, "<plist")]
	tests := map[string]string{
		"no user":             strings.Replace(valid, user, "", 1),
		"user root":           strings.Replace(valid, "<string>_tool-worker</string>\n\t<key>GroupName", "<string>root</string>\n\t<key>GroupName", 1),
		"user id 0":           strings.Replace(valid, "<string>_tool-worker</string>\n\t<key>GroupName", "<string>00</string>\n\t<key>GroupName", 1),
		"group wheel":         strings.Replace(valid, "<string>_tool-worker</string>\n\t<key>WorkingDirectory", "<string>wheel</string>\n\t<key>WorkingDirectory", 1),
		"user as array":       strings.Replace(valid, user, "<key>UserName</key><array><string>_tool-worker</string></array>\n", 1),
		"other label":         strings.Replace(valid, "<key>Label</key>\n\t<string>tool-worker</string>", "<key>Label</key>\n\t<string>tool</string>", 1),
		"other program":       strings.Replace(valid, "<string>/usr/local/bin/tool</string>", "<string>/tmp/tool</string>", 1),
		"extra argument":      strings.Replace(valid, "\t</array>", "\t\t<string>--debug</string>\n\t</array>", 1),
		"argument not string": strings.Replace(valid, "<string>serve</string>", "<integer>1</integer>", 1),
		"program key":         strings.Replace(valid, user, user+"<key>Program</key><string>/bin/sh</string>\n", 1),
		"environment":         strings.Replace(valid, user, user+"<key>EnvironmentVariables</key><dict/>\n", 1),
		"session create":      strings.Replace(valid, user, user+"<key>SessionCreate</key><true/>\n", 1),
		"init groups":         strings.Replace(valid, user, user+"<key>InitGroups</key><false/>\n", 1),
		"keepalive dict":      strings.Replace(valid, "<key>KeepAlive</key>\n\t<true/>", "<key>KeepAlive</key><dict/>", 1),
		"other directory":     strings.Replace(valid, "<string>/var/db/tool-worker</string>", "<string>/</string>", 1),
		"duplicate key":       strings.Replace(valid, user, user+user, 1),
		"key without value":   strings.Replace(valid, "</dict>", "<key>RunAtLoad</key></dict>", 1),
		"value without key":   strings.Replace(valid, user, user+"<string>x</string>\n", 1),
		"unknown element":     strings.Replace(valid, "<true/>", "<maybe/>", 1),
		"attribute":           strings.Replace(valid, "<dict>", `<dict id="1">`, 1),
		"namespace":           strings.Replace(valid, "<true/>", `<x:true xmlns:x="urn:example"/>`, 1),
		"text in dict":        strings.Replace(valid, user, user+"stray\n", 1),
		"element in string":   strings.Replace(valid, "<string>serve</string>", "<string>se<b/>rve</string>", 1),
		"true not empty":      strings.Replace(valid, "<true/>", "<true>no</true>", 1),
		"bad integer":         strings.Replace(valid, user, user+"<key>RunAtLoad</key><integer>x</integer>\n", 1),
		"array top level":     header + `<plist version="1.0"><array/></plist>`,
		"two values":          strings.Replace(valid, "</plist>", "<dict/></plist>", 1),
		"empty plist":         header + `<plist version="1.0"></plist>`,
		"other version":       strings.Replace(valid, `<plist version="1.0">`, `<plist version="2.0">`, 1),
		"extra root attr":     strings.Replace(valid, `<plist version="1.0">`, `<plist version="1.0" x="y">`, 1),
		"other root":          strings.Replace(strings.Replace(valid, "<plist ", "<list ", 1), "</plist>", "</list>", 1),
		"trailing content":    valid + "<dict/>",
		"trailing text":       valid + "x",
		"text before root":    "x" + valid,
		"other instruction":   `<?php x?>` + valid,
		"internal subset":     strings.Replace(valid, `.dtd">`, `.dtd" [<!ENTITY a "b">]>`, 1),
		"unknown entity":      strings.Replace(valid, "serve", "&serve;", 1),
		"unclosed":            strings.TrimSuffix(valid, "</plist>\n"),
		"deep nesting":        strings.Replace(valid, user, user+"<key>KeepAlive</key>"+strings.Repeat("<array>", 20)+strings.Repeat("</array>", 20)+"\n", 1),
		"binary":              "bplist00\x00\x01",
		"json":                `{"Label": "tool-worker"}`,
		"empty":               "",
	}
	for name, plist := range tests {
		t.Run(name, func(t *testing.T) {
			if plist == valid {
				t.Fatal("mutation did not apply")
			}
			if err := ValidatePlist([]byte(plist), example); err == nil {
				t.Fatalf("accepted:\n%s", plist)
			}
		})
	}
}

func TestValidatePlistAcceptsEquivalentForms(t *testing.T) {
	valid := validPlist(t)
	tests := map[string]string{
		"comments and spacing": strings.Replace(valid, "<dict>", "<!-- note -->\n<dict>\n\n<!-- note -->", 1),
		"no header":            valid[strings.Index(valid, "<plist"):],
		"optional keys absent": strings.NewReplacer("<key>RunAtLoad</key>\n\t<true/>\n", "", "<key>KeepAlive</key>\n\t<true/>\n", "",
			"<key>WorkingDirectory</key>\n\t<string>/var/db/tool-worker</string>\n", "").Replace(valid),
		"false values": strings.ReplaceAll(valid, "<true/>", "<false/>"),
		"cdata":        strings.Replace(valid, "<string>serve</string>", "<string><![CDATA[serve]]></string>", 1),
	}
	for name, plist := range tests {
		t.Run(name, func(t *testing.T) {
			if plist == valid {
				t.Fatal("mutation did not apply")
			}
			if err := ValidatePlist([]byte(plist), example); err != nil {
				t.Fatalf("%v\n%s", err, plist)
			}
		})
	}
}
