package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"time"

	"github.com/anlakii/spotui/internal/config"
	"github.com/anlakii/spotui/internal/spotify"
)

func loginUsage(w io.Writer) {
	fmt.Fprintln(w, st.heading.Render("USAGE"))
	fmt.Fprintln(w, "  spotui login "+st.muted.Render("[--config PATH] [--no-browser]"))
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Logs in to the Spotify Web API with OAuth PKCE (no client secret needed).")
	fmt.Fprintln(w, "--no-browser only prints the URL. Over SSH, forward the callback port first:")
	fmt.Fprintln(w, "  "+st.key.Render("ssh -L 8898:127.0.0.1:8898 <host>"))
}

func runLogin(args []string) error {
	fs := newFlagSet("login", loginUsage)
	cfgFlag := fs.String("config", "", "")
	noBrowser := fs.Bool("no-browser", false, "")
	if err := parseFlags(fs, args, loginUsage); err != nil {
		return helpOK(err)
	}
	path, err := configPath(*cfgFlag)
	if err != nil {
		return err
	}
	cfg, err := loadConfig(path)
	if err != nil {
		return err
	}
	return doLogin(cfg, !*noBrowser)
}

func doLogin(cfg config.Config, openBrowser bool) error {
	if cfg.Spotify.ClientID == "" {
		return &friendlyError{
			title: "No Spotify client ID configured",
			hints: []string{
				"Create an app at " + st.url.Render(spotifyDashboard) + " with the Web API enabled",
				"Add the redirect URI " + st.key.Render(cfg.RedirectURI()),
				"Then run " + st.key.Render("spotui setup") + " (or set spotify.client_id in the config)",
			},
		}
	}
	auth, err := newAuthenticator(cfg)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()

	fmt.Println(banner())
	fmt.Println("Logging in to Spotify. Waiting for the callback on " + st.key.Render(cfg.RedirectURI()) + " …")
	err = auth.Login(ctx, func(u string) {
		if openBrowser {
			if berr := spotify.OpenBrowser(u); berr == nil {
				fmt.Println(st.muted.Render("Opened your browser. If nothing happened, open this URL:"))
			} else {
				fmt.Println("Open this URL in a browser:")
			}
		} else {
			fmt.Println("Open this URL in a browser:")
		}
		fmt.Println("  " + st.url.Render(u))
		fmt.Println(st.muted.Render("(Over SSH? Forward the port first: ssh -L " +
			fmt.Sprint(cfg.Spotify.RedirectPort) + ":127.0.0.1:" + fmt.Sprint(cfg.Spotify.RedirectPort) + " <host>)"))
	})
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return &friendlyError{title: "Login cancelled"}
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return &friendlyError{title: "Login timed out", hints: []string{"Run " + st.key.Render("spotui login") + " again"}}
		}
		return &friendlyError{title: "Login failed", cause: err, hints: []string{
			"Check that " + st.key.Render(cfg.RedirectURI()) + " is listed as a redirect URI of your Spotify app",
			"In the app's settings, make sure the Web API is enabled and your account is added under User Management (development mode)",
		}}
	}

	client := spotify.NewClient(auth, nil)
	mctx, mcancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer mcancel()
	me, err := client.Me(mctx)
	if err != nil {
		lineOK(os.Stdout, "Logged in", "token saved (could not fetch profile: "+err.Error()+")")
		return nil
	}
	fmt.Println(st.ok.Render("✓") + " Logged in as " + st.title.Render(me.Name()))
	if me.Product != "" && me.Product != "premium" {
		lineWarn(os.Stdout, "Spotify plan", fmt.Sprintf("%q — Soloist playback requires Spotify Premium", me.Product))
	}
	fmt.Println(st.muted.Render("Start the player with ") + st.key.Render("spotui"))
	return nil
}

func runLogout(args []string) error {
	fs := newFlagSet("logout", printHelp)
	cfgFlag := fs.String("config", "", "")
	if err := parseFlags(fs, args, printHelp); err != nil {
		return helpOK(err)
	}
	path, err := configPath(*cfgFlag)
	if err != nil {
		return err
	}
	cfg, err := loadConfig(path)
	if err != nil {
		return err
	}
	auth, err := newAuthenticator(cfg)
	if err != nil {
		return err
	}
	if err := auth.Logout(); err != nil {
		return &friendlyError{title: "Logout failed", cause: err}
	}
	fmt.Println(st.ok.Render("✓") + " Logged out; the stored Spotify token was removed.")
	fmt.Println(st.muted.Render("To revoke spotui's access entirely, visit https://www.spotify.com/account/apps/"))
	return nil
}
