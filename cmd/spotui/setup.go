package main

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/charmbracelet/huh"

	"github.com/anlakii/spotui/internal/config"
	"github.com/anlakii/spotui/internal/soloist"
	"github.com/anlakii/spotui/internal/ui/icons"
	"github.com/anlakii/spotui/internal/ui/theme"
)

var envNameRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func runSetup(args []string) error {
	fs := newFlagSet("setup", printHelp)
	cfgFlag := fs.String("config", "", "")
	if err := parseFlags(fs, args, printHelp); err != nil {
		return helpOK(err)
	}
	path, err := configPath(*cfgFlag)
	if err != nil {
		return err
	}
	cfg, err := config.Load(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, st.warn.Render("!")+" existing config could not be read; starting from defaults: "+err.Error())
		cfg = config.Default()
	}

	binary := cfg.Soloist.Binary
	if binary == "" {
		if b, err := soloist.FindBinary(""); err == nil {
			binary = b
		}
	}
	keySource := "env"
	if cfg.Soloist.APIKey != "" {
		keySource = "paste"
	}
	envName := cfg.Soloist.APIKeyEnv
	pasted := cfg.Soloist.APIKey
	deviceName := cfg.Soloist.DeviceName
	clientID := cfg.Spotify.ClientID
	themeName := cfg.UI.Theme
	iconSet := cfg.UI.Icons
	login := cfg.Spotify.ClientID == ""

	supported, dlURL := soloist.Supported()
	binDesc := "Path to the soloist executable. Leave empty to auto-detect from PATH.\n" +
		"Download: " + dlURL
	if !supported {
		binDesc += "\nNote: Soloist has no build for this platform; you can still attach to a Soloist running elsewhere (--attach host:port)."
	}

	themeOpts := []huh.Option[string]{}
	for _, n := range theme.Names() {
		themeOpts = append(themeOpts, huh.NewOption(n, n))
	}
	iconOpts := []huh.Option[string]{}
	for _, n := range icons.Names() {
		s := icons.ByName(n)
		preview := strings.Join([]string{s.Play, s.Pause, s.Next, s.Shuffle, s.Repeat, s.Heart, s.Album, s.Playlist, s.Search}, " ")
		label := fmt.Sprintf("%-8s %s", n, preview)
		if n == "nerd" {
			label += "  (needs a Nerd Font)"
		}
		iconOpts = append(iconOpts, huh.NewOption(label, n))
	}

	form := huh.NewForm(
		huh.NewGroup(
			huh.NewNote().
				Title("Welcome to spotui").
				Description("spotui plays music through Spotify Soloist, a headless Spotify Connect\n"+
					"player, and browses your library with the Spotify Web API.\n\n"+
					"You need: Spotify Premium, a Soloist build, a Soloist API key and a\n"+
					"Spotify app client ID. This wizard writes "+path+"."),
			huh.NewInput().
				Title("Soloist binary").
				Description(binDesc).
				Placeholder("auto-detect").
				Value(&binary).
				Validate(func(s string) error {
					if strings.TrimSpace(s) == "" {
						return nil
					}
					_, err := soloist.FindBinary(s)
					return err
				}),
		),
		huh.NewGroup(
			huh.NewSelect[string]().
				Title("Soloist API key").
				Description("Create a key at "+config.SoloistDashboardURL).
				Options(
					huh.NewOption("Read it from an environment variable (recommended)", "env"),
					huh.NewOption("Store it in the config file", "paste"),
				).
				Value(&keySource),
		),
		huh.NewGroup(
			huh.NewInput().
				Title("Environment variable name").
				Description("spotui reads the key from this variable at startup.").
				Value(&envName).
				Validate(func(s string) error {
					if !envNameRe.MatchString(s) {
						return errors.New("not a valid variable name")
					}
					return nil
				}),
		).WithHideFunc(func() bool { return keySource != "env" }),
		huh.NewGroup(
			huh.NewInput().
				Title("Paste your Soloist API key").
				Description("Warning: stored in plain text in the config file (permissions 0600).").
				EchoMode(huh.EchoModePassword).
				Value(&pasted).
				Validate(func(s string) error {
					if strings.TrimSpace(s) == "" {
						return errors.New("the key is required (or choose the environment variable option)")
					}
					return nil
				}),
		).WithHideFunc(func() bool { return keySource != "paste" }),
		huh.NewGroup(
			huh.NewInput().
				Title("Device name").
				Description("How this player appears in Spotify Connect device lists.").
				Value(&deviceName).
				Validate(func(s string) error {
					if strings.TrimSpace(s) == "" {
						return errors.New("required")
					}
					return nil
				}),
		),
		huh.NewGroup(
			huh.NewNote().
				Title("Spotify app (for your library and search)").
				Description("1. Open "+spotifyDashboard+" and create an app.\n"+
					"2. Add this Redirect URI: "+cfg.RedirectURI()+"\n"+
					"3. Tick \"Web API\" under APIs used, and save.\n"+
					"4. Copy the Client ID (no secret is needed: spotui uses PKCE)."),
			huh.NewInput().
				Title("Spotify client ID").
				Description("Leave empty to skip; playback still works, but browsing will not.").
				Value(&clientID).
				Validate(func(s string) error {
					if strings.ContainsAny(strings.TrimSpace(s), " \t") {
						return errors.New("client IDs contain no spaces")
					}
					return nil
				}),
		),
		huh.NewGroup(
			huh.NewSelect[string]().
				Title("Theme").
				Description("Press T in the app to cycle themes.").
				Options(themeOpts...).
				Value(&themeName),
			huh.NewSelect[string]().
				Title("Icons").
				Description("Pick the row that renders correctly in your terminal.").
				Options(iconOpts...).
				Value(&iconSet),
		),
		huh.NewGroup(
			huh.NewConfirm().
				Title("Log in to Spotify now?").
				Description("Opens your browser for the Spotify login (spotui login).").
				Value(&login),
		).WithHideFunc(func() bool { return strings.TrimSpace(clientID) == "" }),
	).WithTheme(huh.ThemeCharm())

	if err := form.Run(); err != nil {
		if errors.Is(err, huh.ErrUserAborted) {
			fmt.Println(st.muted.Render("Setup cancelled; nothing was saved."))
			return nil
		}
		return err
	}

	cfg.Soloist.Binary = strings.TrimSpace(binary)
	if keySource == "env" {
		cfg.Soloist.APIKeyEnv = envName
		cfg.Soloist.APIKey = ""
	} else {
		cfg.Soloist.APIKey = strings.TrimSpace(pasted)
	}
	cfg.Soloist.DeviceName = strings.TrimSpace(deviceName)
	cfg.Spotify.ClientID = strings.TrimSpace(clientID)
	cfg.UI.Theme = themeName
	cfg.UI.Icons = iconSet
	if err := cfg.Validate(); err != nil {
		return &friendlyError{title: "The settings are not valid", cause: err}
	}
	if err := config.Save(path, cfg); err != nil {
		return &friendlyError{title: "Could not save the config", cause: err}
	}
	fmt.Println(st.ok.Render("✓") + " Saved " + st.key.Render(path))
	if keySource == "env" && os.Getenv(envName) == "" {
		lineWarn(os.Stdout, "API key", envName+" is not set in this shell; "+envHint(envName))
	}

	if login && cfg.Spotify.ClientID != "" {
		fmt.Println()
		if err := doLogin(cfg, true); err != nil {
			printError(os.Stderr, err)
			fmt.Println(st.muted.Render("You can retry later with ") + st.key.Render("spotui login"))
		}
	}
	fmt.Println()
	fmt.Println(st.heading.Render("First run"))
	fmt.Println("  Start " + st.key.Render("spotui") + ". The first time, open the Spotify app on a phone or computer")
	fmt.Println("  on the same network and pick " + st.key.Render("“"+cfg.Soloist.DeviceName+"”") + " from the device list once,")
	fmt.Println("  so the Soloist device is paired with your account.")
	fmt.Println("  Check everything with " + st.key.Render("spotui doctor") + ".")
	return nil
}
