package server

import (
	"github.com/himasifunej/himasif-space/internal/api"
	"strings"
)

func renderWAText(c api.WAConnection, kind, title, body string, values ...map[string]string) string {
	template := c.Templates[kind]
	if template == "" {
		template = "{body}"
	}
	// Body is mandatory even for configurations written by an earlier version;
	// a reply must never hide whether the requested action actually succeeded.
	// A task reminder's own tokens may carry its whole content instead, so
	// its custom template that uses {judul} is not given a second copy of
	// the body.
	if kind == "reminder" && strings.Contains(template, "{judul}") {
		// the template already holds the task reminder's content
	} else if !strings.Contains(template, "{body}") {
		template += "\n{body}"
	}
	replacements := map[string]string{"body": body, "title": title, "name": c.DisplayName, "greeting": c.Greeting}
	if len(values) > 0 {
		for token, value := range values[0] {
			replacements[token] = value
		}
	}
	pairs := make([]string, 0, len(replacements)*2)
	for token, value := range replacements {
		pairs = append(pairs, "{"+token+"}", value)
	}
	rendered := strings.NewReplacer(pairs...).Replace(template)
	if c.Greeting != "" && !strings.Contains(template, "{greeting}") {
		rendered = c.Greeting + "\n" + rendered
	}
	if c.DisplayName != "" && !strings.Contains(template, "{name}") {
		rendered = c.DisplayName + "\n" + rendered
	}
	runes := []rune(rendered)
	if len(runes) > 14000 {
		return string(runes[:14000]) + "\n" + waTextLanguage(c.Language, "truncated")
	}
	return rendered
}
