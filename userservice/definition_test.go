package userservice

import (
	"strings"
	"testing"
)

var testConfig = Config{Program: "tool", Name: "tool-agent", Args: []string{"run", "--port=8080"}}

func TestUnit(t *testing.T) {
	unit, err := Unit(testConfig)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"ExecStart=%h/.local/bin/tool run --port=8080\n", "WantedBy=default.target\n", "Description=tool-agent\n"} {
		if !strings.Contains(string(unit), line) {
			t.Errorf("unit lacks %q:\n%s", line, unit)
		}
	}
	if err := ValidateUnit(unit, testConfig); err != nil {
		t.Fatal(err)
	}
	if got := UnitEntry("tool-agent"); got != "lib/systemd/user/tool-agent.service" {
		t.Fatalf("UnitEntry = %q", got)
	}
	if _, err := Unit(Config{Program: "Tool"}); err == nil {
		t.Fatal("invalid program accepted")
	}
}

func TestValidateUnitRejects(t *testing.T) {
	valid, _ := Unit(testConfig)
	replace := func(old, new string) string { return strings.Replace(string(valid), old, new, 1) }
	service := func(extra string) string { return replace("[Service]\n", "[Service]\n"+extra+"\n") }
	tests := []struct {
		name, unit, want string
	}{
		{"no service", "[Unit]\nDescription=x\n", "no [Service]"},
		{"malformed", "[Service\nExecStart=x\n", "malformed section"},
		{"outside section", "ExecStart=x\n", "outside a section"},
		{"no assignment", service("garbage"), "not a key=value"},
		{"other program", replace("%h/.local/bin/tool", "/bin/sh"), "ExecStart must run"},
		{"absolute path", replace("%h/.local/bin/tool", "/home/example/.local/bin/tool"), "ExecStart must run"},
		{"program prefix", replace("%h/.local/bin/tool run", "%h/.local/bin/toolbox run"), "ExecStart must run"},
		{"plus prefix", replace("ExecStart=", "ExecStart=+"), "ExecStart must run"},
		{"bang prefix", replace("ExecStart=", "ExecStart=-!"), "ExecStart must run"},
		{"at prefix", replace("ExecStart=", "ExecStart=@"), "ExecStart must run"},
		{"missing start", replace("ExecStart=", "#ExecStart="), "exactly once"},
		{"two starts", service("ExecStart=%h/.local/bin/tool"), "exactly once"},
		{"pre command", service("ExecStartPre=/usr/bin/env"), "ExecStartPre must run"},
		{"stop command", service("ExecStop=-/bin/kill x"), "ExecStop must run"},
		{"user", service("User=example"), "User is not allowed"},
		{"group in unit section", replace("[Unit]\n", "[Unit]\nGroup=wheel\n"), "Group is not allowed"},
		{"groups", service("SupplementaryGroups=wheel"), "SupplementaryGroups is not allowed"},
		{"capabilities", service("AmbientCapabilities=CAP_NET_ADMIN"), "AmbientCapabilities is not allowed"},
		{"dynamic user", service("DynamicUser=yes"), "DynamicUser is not allowed"},
		{"dynamic user garbage", service("DynamicUser=perhaps"), "DynamicUser is not allowed"},
		{"permissions", service("PermissionsStartOnly=true"), "PermissionsStartOnly is not allowed"},
		{"privileges off", replace("NoNewPrivileges=yes", "NoNewPrivileges=no"), "NoNewPrivileges must be yes"},
		{"privileges undone", replace("NoNewPrivileges=yes\n", "NoNewPrivileges=yes\nNoNewPrivileges=\n"), "NoNewPrivileges must be yes"},
		{"no restart", replace("Restart=on-failure", "Restart=no"), "Restart must be"},
		{"no login", replace("WantedBy=default.target", "WantedBy=multi-user.target"), "WantedBy must list"},
		{"login reset", replace("WantedBy=default.target\n", "WantedBy=default.target\nWantedBy=\n"), "WantedBy must list"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateUnit([]byte(tt.unit), testConfig)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err %v, want %q", err, tt.want)
			}
		})
	}
	if err := ValidateUnit(valid, Config{Program: "../tool"}); err == nil {
		t.Fatal("invalid config accepted")
	}
	// Comments, continuation lines, an allowed prefix and an explicit false are read like systemd reads them.
	ok := service("# User=root\nDynamicUser=no\nExecStop=-%h/.local/bin/tool \\\n  stop")
	if err := ValidateUnit([]byte(ok), testConfig); err != nil {
		t.Fatal(err)
	}
}

const testProgram = "/Users/example & co/.local/bin/tool"

func TestLaunchAgent(t *testing.T) {
	plist := launchAgent(testConfig, testProgram)
	if !strings.Contains(string(plist), "<string>/Users/example &amp; co/.local/bin/tool</string>") {
		t.Fatalf("program not escaped:\n%s", plist)
	}
	if err := validateLaunchAgent(plist, testConfig, testProgram); err != nil {
		t.Fatalf("%v\n%s", err, plist)
	}
}

func TestValidateLaunchAgentRejects(t *testing.T) {
	valid := string(launchAgent(testConfig, testProgram))
	replace := func(old, new string) string { return strings.Replace(valid, old, new, 1) }
	addKey := func(key string) string { return replace("<dict>\n", "<dict>\n"+key+"\n") }
	tests := []struct {
		name, plist, want string
	}{
		{"not xml", "<plist", "not well-formed"},
		{"trailing element", valid + "<plist/>", "after its end"},
		{"trailing text", valid + "x", "after its end"},
		{"other root", strings.ReplaceAll(valid, "plist version=\"1.0\"", "list version=\"1.0\""), "not well-formed"},
		{"other version", replace(`<plist version="1.0">`, `<plist version="2.0">`), "plist version 1.0"},
		{"namespace", replace(`<plist version="1.0">`, `<plist xmlns="urn:example" version="1.0">`), "plist version 1.0"},
		{"two dicts", replace("</plist>", "<dict/></plist>"), "plist version 1.0"},
		{"text in dict", replace("<dict>\n", "<dict>\nx"), "key and value pairs"},
		{"odd dict", addKey("<key>Extra</key>"), "key and value pairs"},
		{"value as key", addKey("<string>x</string><string>y</string>"), "key and value pairs"},
		{"user", addKey("<key>UserName</key><string>root</string>"), "UserName is not allowed"},
		{"group", addKey("<key>GroupName</key><string>wheel</string>"), "GroupName is not allowed"},
		{"program key", addKey("<key>Program</key><string>/bin/sh</string>"), "Program is not allowed"},
		{"duplicate", addKey("<key>RunAtLoad</key><true/>"), "set twice"},
		{"label", replace("<string>tool-agent</string>", "<string>other</string>"), "Label must be"},
		{"other program", replace("<string>/Users/example &amp; co/.local/bin/tool</string>", "<string>/bin/sh</string>"), "ProgramArguments must"},
		{"no arguments", valid[:strings.Index(valid, "<array>")+7] + valid[strings.Index(valid, "</array>"):], "ProgramArguments must"},
		{"non-string argument", replace("<string>run</string>", "<integer>1</integer>"), "ProgramArguments must"},
		{"keep alive off", replace("<key>KeepAlive</key>\n\t<true/>", "<key>KeepAlive</key>\n\t<false/>"), "KeepAlive must be true"},
		{"missing keep alive", replace("<key>KeepAlive</key>\n\t<true/>", ""), "KeepAlive is missing"},
		{"attribute", replace("<true/>", `<true x="1"/>`), "RunAtLoad must be true"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateLaunchAgent([]byte(tt.plist), testConfig, testProgram)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err %v, want %q\n%s", err, tt.want, tt.plist)
			}
		})
	}
}

func TestRunEntry(t *testing.T) {
	const program = `C:\Users\example\AppData\Local\Programs\tool\bin\tool.exe`
	entry, err := runEntry(testConfig, program)
	if err != nil || entry != `"`+program+`" run --port=8080` {
		t.Fatalf("entry %q, %v", entry, err)
	}
	for _, ok := range []string{entry, `"` + strings.ToUpper(program) + `"`} {
		if err := validateRunEntry(ok, program); err != nil {
			t.Fatalf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{
		program + " run",
		`"C:\Windows\System32\cmd.exe" /c ` + program,
		`"` + program + `"run`,
		`"` + program + `.bak"`,
		`"` + program + `" run & calc`,
		`"` + program + `"  run`,
		`"` + program + `" "quoted"`,
		"",
	} {
		if err := validateRunEntry(bad, program); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if _, err := runEntry(testConfig, `C:\a"b\tool.exe`); err == nil {
		t.Fatal("quote in program path accepted")
	}
}
