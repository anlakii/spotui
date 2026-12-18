package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/anlakii/spotui/internal/config"
)

func configUsage(w io.Writer) {
	fmt.Fprintln(w, st.heading.Render("USAGE"))
	fmt.Fprintln(w, "  spotui config path "+st.muted.Render("  print the config file location"))
	fmt.Fprintln(w, "  spotui config edit "+st.muted.Render("  open it in $VISUAL / $EDITOR (created if missing)"))
	fmt.Fprintln(w, "  spotui config show "+st.muted.Render("  print the effective config (secrets redacted)"))
}

func runConfig(args []string) error {
	fs := newFlagSet("config", configUsage)
	cfgFlag := fs.String("config", "", "")
	if err := parseFlags(fs, args, configUsage); err != nil {
		return helpOK(err)
	}
	path, err := configPath(*cfgFlag)
	if err != nil {
		return err
	}
	sub := "path"
	if fs.NArg() > 0 {
		sub = fs.Arg(0)
	}
	switch sub {
	case "path":
		fmt.Println(path)
		return nil
	case "show":
		cfg, err := loadConfig(path)
		if err != nil {
			return err
		}
		if cfg.Soloist.APIKey != "" {
			cfg.Soloist.APIKey = "<redacted>"
		}
		return toml.NewEncoder(os.Stdout).Encode(cfg)
	case "edit":
		return editConfig(path)
	}
	configUsage(os.Stderr)
	return errSilent
}

func editConfig(path string) error {
	if !fileExists(path) {
		if err := config.Save(path, config.Default()); err != nil {
			return err
		}
		fmt.Println(st.muted.Render("Created " + path))
	}
	var cmd *exec.Cmd
	editor := os.Getenv("VISUAL")
	if editor == "" {
		editor = os.Getenv("EDITOR")
	}
	switch {
	case editor != "":
		parts := strings.Fields(editor)
		cmd = exec.Command(parts[0], append(parts[1:], path)...)
	case runtime.GOOS == "windows":
		cmd = exec.Command("notepad", path)
	case runtime.GOOS == "darwin":
		cmd = exec.Command("open", "-W", "-t", path)
	default:
		cmd = exec.Command("xdg-open", path)
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return &friendlyError{title: "Could not open an editor", cause: err,
			hints: []string{"Set $EDITOR, or edit " + st.key.Render(path) + " by hand"}}
	}
	// xdg-open returns immediately, so this check may run before the edit.
	if editor != "" || runtime.GOOS != "linux" {
		cfg, err := config.Load(path)
		if err == nil {
			err = cfg.Validate()
		}
		if err != nil {
			printError(os.Stderr, &friendlyError{title: "The config has problems", cause: err})
			return errSilent
		}
		fmt.Println(st.ok.Render("✓") + " Config is valid")
	}
	return nil
}
