package cli

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/ContextYall/cyall/internal/api"
	"github.com/ContextYall/cyall/internal/config"
	"github.com/spf13/cobra"
)

// waitlistSource tells the server which signups came from cyall.
const waitlistSource = "cyall-cli"

// maxNote is how many characters of a note the server keeps. It drops the rest
// without saying so, so cyall refuses a longer one.
const maxNote = 500

// signupField is one answer the waitlist needs: its name in the API, the flag
// that gives it, and what to call it.
type signupField struct {
	name, flag, label string
	value             *string
}

func newWaitlistCmd(a *App) *cobra.Command {
	var s api.Signup
	cmd := &cobra.Command{
		Use:   "waitlist",
		Short: "Join the ContextY'all beta waitlist",
		Long: `Join the waitlist for the ContextY'all beta. You don't need an account or an
API key, and none is sent.

waitlist asks for your first name, last name and email address, and one
optional question. Flags answer them ahead of time; without a terminal to ask
on, --first-name, --last-name and --email are required.

You join at ` + DefaultHost + `, whatever profile you use, unless --host or
CYALL_HOST names another server. Joining again with the same email address
updates your details.`,
		Example: `  cyall waitlist
  cyall waitlist --first-name Ada --last-name Lovelace --email ada@example.com`,
		Args: noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			host := a.host
			if host == "" {
				host = os.Getenv("CYALL_HOST")
			}
			if host == "" {
				host = DefaultHost
			}
			host, err := config.NormalizeHost(host)
			if err != nil {
				return usageErr(err.Error())
			}

			s.Note = strings.TrimSpace(s.Note)
			if problem := noteProblem(s.Note); problem != "" {
				return usageErr("--note: " + problem)
			}
			fields := []signupField{
				{"firstName", "--first-name", "First name", &s.FirstName},
				{"lastName", "--last-name", "Last name", &s.LastName},
				{"email", "--email", "Email", &s.Email},
			}
			var missing []string
			for _, f := range fields {
				*f.value = strings.TrimSpace(*f.value)
				if *f.value != "" {
					continue
				}
				if !a.Interactive() {
					missing = append(missing, f.flag)
				} else if err := a.askSignup(f); err != nil {
					return err
				}
			}
			if len(missing) > 0 {
				return argsErr(cmd, "no terminal to ask for your details: pass "+strings.Join(missing, ", "))
			}
			if a.Interactive() && !cmd.Flags().Changed("note") {
				if s.Note, err = a.askNote(); err != nil {
					return err
				}
			}
			s.Source = waitlistSource

			// The server decides what a valid name and address are. On a
			// terminal, ask again for just the answers it refused.
			const tries = 3
			c := a.newClient(host, "", "")
			for i := 1; ; i++ {
				// None of these is ever a key, and they are about to be sent.
				for _, v := range []string{s.FirstName, s.LastName, s.Email, s.Note} {
					if config.HasKey(v) {
						return usageErr("one of those answers looks like an API key. Nothing was sent. The waitlist doesn't need a key")
					}
				}
				ctx, cancel := a.ctx()
				err := c.JoinWaitlist(ctx, s)
				cancel()
				if err == nil {
					break
				}
				var ae *api.Error
				if !errors.As(err, &ae) || ae.Code != "invalid_signup" {
					return waitlistErr(err, host)
				}
				var problems []string
				for _, f := range fields {
					problem := ae.Fields[f.name]
					if problem == "" {
						continue
					}
					problems = append(problems, fmt.Sprintf("%s: %s", f.flag, problem))
					if a.Interactive() && i < tries {
						// Not infof: --quiet must not hide why it's asking again.
						fmt.Fprintln(a.Err, safeLine(problem))
						if err := a.askSignup(f); err != nil {
							return err
						}
					}
				}
				if len(problems) == 0 {
					return &ExitError{Code: ExitUsage, Msg: "the server refused those details", API: ae}
				}
				if !a.Interactive() || i == tries {
					return &ExitError{Code: ExitUsage, Msg: strings.Join(problems, "\n"), API: ae}
				}
			}

			if a.jsonOut {
				return writeJSON(a, map[string]string{"status": "joined", "host": host})
			}
			a.infof("You're on the list. We'll email you when your invite is ready.")
			return nil
		},
	}
	cmd.Flags().StringVar(&s.FirstName, "first-name", "", "your first name")
	cmd.Flags().StringVar(&s.LastName, "last-name", "", "your last name")
	cmd.Flags().StringVar(&s.Email, "email", "", "your email address, where the invite goes")
	cmd.Flags().StringVar(&s.Note, "note", "", "what you want to use ContextY'all for (optional, up to 500 characters)")
	return cmd
}

// askSignup asks for one answer, again if it's left empty.
func (a *App) askSignup(f signupField) error {
	const tries = 3
	for i := 0; i < tries; i++ {
		v, err := a.prompt(f.label, "")
		if err != nil {
			return err
		}
		if v != "" {
			*f.value = v
			return nil
		}
	}
	return usageErr(fmt.Sprintf("no %s was entered", strings.ToLower(f.label)))
}

// askNote asks the optional question, again if the answer is too long.
func (a *App) askNote() (string, error) {
	const tries = 3
	for i := 1; ; i++ {
		v, err := a.prompt("What do you want to use ContextY'all for? (optional, one line, press Enter to skip)", "")
		if err != nil {
			return "", err
		}
		problem := noteProblem(v)
		if problem == "" {
			return v, nil
		}
		if i == tries {
			return "", usageErr("--note: " + problem)
		}
		// Not infof: --quiet must not hide why it's asking again.
		fmt.Fprintln(a.Err, problem)
	}
}

// noteProblem says what's wrong with a note, or "" if it fits. The server
// counts a Windows line ending as one character.
func noteProblem(note string) string {
	n := utf8.RuneCountInString(strings.ReplaceAll(note, "\r\n", "\n"))
	if n <= maxNote {
		return ""
	}
	return fmt.Sprintf("Use up to %d characters. That was %d.", maxNote, n)
}

// waitlistErr is apiErr with the waitlist's own refusals put in plain words.
func waitlistErr(err error, host string) error {
	var ae *api.Error
	if errors.As(err, &ae) {
		msg := ""
		switch {
		case ae.Code == "waitlist_closed":
			msg = fmt.Sprintf("the waitlist at %s isn't open yet", host)
		case ae.Code == "waitlist_unavailable":
			msg = "the server couldn't save your place. Try again in a minute"
		case ae.Code == "rate_limited":
			// There is a limit per ten minutes and one per day.
			msg = "too many sign-ups are coming in right now. Wait ten minutes and try again"
			if ae.RetryAfter > 10*60 {
				msg = "too many sign-ups came from your network today. Try again tomorrow"
			}
		case ae.Status == 404:
			msg = fmt.Sprintf("%s has no waitlist", host)
		}
		if msg != "" {
			return &ExitError{Code: codeForStatus(ae.Status), Msg: msg, API: ae}
		}
	}
	return apiErr(err, "")
}
