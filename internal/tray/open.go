package tray

import "os/exec"

// OpenArgs is the command that opens a file with the OS handler.
func OpenArgs(goos, path string) (string, []string) {
	switch goos {
	case "windows":
		return "rundll32", []string{"url.dll,FileProtocolHandler", path}
	case "darwin":
		return "open", []string{path}
	}
	return "xdg-open", []string{path}
}

// OpenCommand builds the command for opening a file; on Windows it runs
// without a console window.
func OpenCommand(goos, path string) *exec.Cmd {
	name, args := OpenArgs(goos, path)
	cmd := exec.Command(name, args...)
	hideWindow(cmd)
	return cmd
}

// StartArgs are the arguments for starting the proxy.
func StartArgs(config string) []string {
	args := []string{"serve"}
	if config != "" {
		args = append(args, "-config", config)
	}
	return args
}

// StartCommand builds the detached "ailter serve" command: no console window
// on Windows, a new session elsewhere, no inherited stdio. Starting it does
// not tie it to the tray: quitting the tray never stops it.
func StartCommand(ailter, config string) *exec.Cmd {
	cmd := exec.Command(ailter, StartArgs(config)...)
	detach(cmd)
	return cmd
}

// Launch starts cmd and reaps it in the background, without waiting.
func Launch(cmd *exec.Cmd) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
