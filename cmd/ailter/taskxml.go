package main

import (
	"context"
	"encoding/binary"
	"encoding/csv"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/dv-proj/ailter/internal/vocab"
	"github.com/dv-proj/ailter/internal/wire"
)

// taskArguments builds the arguments of the proxy task action. Paths are
// quoted so that spaces work; a double quote or line break in a path is
// rejected earlier. -hide-console closes the console window the task would
// otherwise leave open.
func taskArguments(cfg string) string {
	return fmt.Sprintf(`%s %s "%s" %s`, vocab.CmdServe, vocab.FlagConfig.Arg(), cfg, vocab.FlagHideConsole.Arg())
}

// trayTaskArguments builds the arguments of the tray task action: monitor
// only, the tray never starts the proxy (the "ailter" task does).
func trayTaskArguments(cfg string) string {
	return fmt.Sprintf(`%s "%s"`, vocab.FlagConfig.Arg(), cfg)
}

func xmlEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&apos;").Replace(s)
}

// taskSpec is what differs between the proxy task and the tray task.
type taskSpec struct {
	description string
	exe, args   string
	restart     bool // restart on failure every minute (proxy only)
}

// buildTaskXML renders the proxy task definition (schema 1.2).
func buildTaskXML(userID, exe, cfg string) string {
	return renderTaskXML(userID, taskSpec{
		description: vocab.ProductName + " local filtering proxy",
		exe:         exe, args: taskArguments(cfg), restart: true,
	})
}

// buildTrayTaskXML renders the tray task definition: same logon trigger, no
// restart policy, no time limit, hidden, one instance.
func buildTrayTaskXML(userID, exe, cfg string) string {
	return renderTaskXML(userID, taskSpec{
		description: vocab.ProductName + " tray icon (status of the local filtering proxy)",
		exe:         exe, args: trayTaskArguments(cfg),
	})
}

func renderTaskXML(userID string, t taskSpec) string {
	u := xmlEscape(userID)
	restart := ""
	if t.restart {
		restart = `
    <RestartOnFailure>
      <Interval>PT1M</Interval>
      <Count>999</Count>
    </RestartOnFailure>`
	}
	return `<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <RegistrationInfo>
    <Description>` + xmlEscape(t.description) + `</Description>
  </RegistrationInfo>
  <Triggers>
    <LogonTrigger>
      <Enabled>true</Enabled>
      <UserId>` + u + `</UserId>
    </LogonTrigger>
  </Triggers>
  <Principals>
    <Principal id="Author">
      <UserId>` + u + `</UserId>
      <LogonType>InteractiveToken</LogonType>
      <RunLevel>LeastPrivilege</RunLevel>
    </Principal>
  </Principals>
  <Settings>
    <MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <AllowHardTerminate>true</AllowHardTerminate>
    <StartWhenAvailable>true</StartWhenAvailable>
    <RunOnlyIfNetworkAvailable>false</RunOnlyIfNetworkAvailable>
    <IdleSettings>
      <StopOnIdleEnd>false</StopOnIdleEnd>
      <RestartOnIdle>false</RestartOnIdle>
    </IdleSettings>
    <AllowStartOnDemand>true</AllowStartOnDemand>
    <Enabled>true</Enabled>
    <Hidden>true</Hidden>
    <RunOnlyIfIdle>false</RunOnlyIfIdle>
    <WakeToRun>false</WakeToRun>
    <ExecutionTimeLimit>PT0S</ExecutionTimeLimit>
    <Priority>7</Priority>` + restart + `
  </Settings>
  <Actions Context="Author">
    <Exec>
      <Command>` + xmlEscape(t.exe) + `</Command>
      <Arguments>` + xmlEscape(t.args) + `</Arguments>
    </Exec>
  </Actions>
</Task>
`
}

// encodeUTF16LE returns s as UTF-16LE with a byte order mark.
func encodeUTF16LE(s string) []byte {
	u := utf16.Encode([]rune(s))
	b := make([]byte, 2, 2+2*len(u))
	b[0], b[1] = 0xFF, 0xFE
	for _, c := range u {
		b = binary.LittleEndian.AppendUint16(b, c)
	}
	return b
}

// parseTaskStatus extracts the state column from `schtasks /Query /FO CSV /NH`
// (TaskName, Next Run Time, Status). Column order does not depend on the locale;
// the state text itself is localized, so it is shown but never compared.
func parseTaskStatus(out string) string {
	r := csv.NewReader(strings.NewReader(strings.TrimSpace(out)))
	r.FieldsPerRecord = -1
	rec, err := r.Read()
	if err != nil || len(rec) < 3 {
		return ""
	}
	return strings.TrimSpace(rec[2])
}

// healthURL builds the health check URL for a listen address.
func healthURL(listen string) string {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return "http://" + listen + wire.HealthPath
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port) + wire.HealthPath
}

func checkHealth(url string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "error: " + err.Error()
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "unreachable"
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "unhealthy (" + resp.Status + ")"
	}
	return "ok"
}
