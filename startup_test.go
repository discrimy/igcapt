package main

import (
	"os"
	"os/exec"
	"testing"
)

func TestStartupTaskMigration(t *testing.T) {
	const elevated = `<RunLevel>HighestAvailable</RunLevel>`
	const unlimited = `<ExecutionTimeLimit>PT0S</ExecutionTimeLimit>`
	for _, tc := range []struct {
		name, principal, settings string
		want                      bool
	}{
		{"implicit 72 hours", elevated, "", true},
		{"explicit 72 hours", elevated, `<ExecutionTimeLimit>PT72H</ExecutionTimeLimit>`, true},
		{"not elevated", `<RunLevel>LeastPrivilege</RunLevel>`, unlimited, true},
		{"already updated", elevated, unlimited, false},
		{"disabled", elevated, `<Enabled>false</Enabled>`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const triggers = `<Triggers><LogonTrigger><Enabled>false</Enabled><ExecutionTimeLimit>PT0S</ExecutionTimeLimit></LogonTrigger></Triggers>`
			definition := `<Task>` + triggers + `<Principals><Principal>` + tc.principal + `</Principal></Principals><Settings>` + tc.settings + `</Settings></Task>`
			if got := taskNeedsMigration(definition); got != tc.want {
				t.Fatalf("migration = %t, want %t", got, tc.want)
			}
		})
	}
}

func TestStartupTaskDefinition(t *testing.T) {
	const path = `C:\Program Files\Язык & Input\igcapt.exe`
	// TASK_VALIDATE_ONLY checks the definition without installing a task.
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", startupTaskScript+`
		$d = Get-StartupDefinition $null
		$folder.RegisterTaskDefinition('igcapt-validation', $d, 1, $null, $null, 3, $null) | Out-Null
		if ($d.Settings.ExecutionTimeLimit -ne 'PT0S') { throw $d.Settings.ExecutionTimeLimit }
		if ($d.Principal.RunLevel -ne 1 -or $d.Principal.LogonType -ne 3) { throw 'not elevated interactive' }
		if ($d.Triggers.Item(1).Type -ne 9) { throw 'not a logon trigger' }
		if ($d.Actions.Item(1).Path -cne $env:IGCAPT_EXE) { throw 'incorrect executable' }
		$d.Settings.ExecutionTimeLimit = 'PT72H'
		$d.Actions.Item(1).Path = '"' + $env:IGCAPT_EXE + '"'
		$updated = Get-StartupDefinition $d
		if ($updated.Settings.ExecutionTimeLimit -ne 'PT0S') { throw 'legacy timeout retained' }
		$updated.XmlText
		$d.Actions.Item(1).Path = 'C:\Other\igcapt.exe'
		if ($null -ne (Get-StartupDefinition $d)) { throw 'redirected another installation' }
		$d.Actions.Item(1).Path = $env:IGCAPT_EXE
		$d.Settings.Enabled = $false
		if ($null -ne (Get-StartupDefinition $d)) { throw 're-enabled disabled task' }`)
	cmd.Env = append(os.Environ(), "IGCAPT_EXE="+path)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("Task Scheduler: %v: %s", err, out)
	}
	if taskNeedsMigration(string(out)) {
		t.Fatal("Task Scheduler round trip would trigger migration again")
	}
}
