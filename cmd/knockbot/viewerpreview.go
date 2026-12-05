package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// A card for a link an agent sent. The service fetches it, not the viewer: the
// viewer is a local page and cannot read another origin, and pointing somebody's
// browser at whatever came back is a worse idea than doing it here, once, with
// a timeout and a size limit.
//
// It is a preview, not a renderer. Title, description, site - the three things
// that tell you whether to click.

var (
	reTitle = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	reMeta  = regexp.MustCompile(`(?is)<meta[^>]+>`)
	reAttr  = regexp.MustCompile(`(?is)(property|name|content)\s*=\s*"([^"]*)"`)
	reTag   = regexp.MustCompile(`(?is)<[^>]+>`)
)

func (a *app) viewerPreview(link string) (string, string) {
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", "that is not a link we can fetch"
	}
	client := &http.Client{
		Timeout: 6 * time.Second,
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if len(via) >= 4 {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}
	req, _ := http.NewRequest("GET", u.String(), nil)
	req.Header.Set("User-Agent", "KnockBot link preview")
	resp, err := client.Do(req)
	if err != nil {
		return "", "could not reach it"
	}
	defer resp.Body.Close()

	// Enough for a head section. A preview has no business reading a whole page.
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 200*1024))
	page := string(body)

	out := map[string]string{
		"url":  u.String(),
		"site": u.Host,
	}
	if m := reTitle.FindStringSubmatch(page); len(m) == 2 {
		out["title"] = clean(m[1])
	}
	for _, tag := range reMeta.FindAllString(page, -1) {
		var key, val string
		for _, at := range reAttr.FindAllStringSubmatch(tag, -1) {
			switch strings.ToLower(at[1]) {
			case "property", "name":
				key = strings.ToLower(at[2])
			case "content":
				val = at[2]
			}
		}
		switch key {
		case "og:title", "twitter:title":
			if out["title"] == "" {
				out["title"] = clean(val)
			}
		case "og:description", "twitter:description", "description":
			if out["description"] == "" {
				out["description"] = clean(val)
			}
		case "og:site_name":
			out["site"] = clean(val)
		}
	}
	if out["title"] == "" {
		out["title"] = u.Host + u.Path
	}
	if resp.StatusCode >= 400 {
		out["note"] = resp.Status
	}
	b, err := json.Marshal(out)
	if err != nil {
		return "", "could not read what came back"
	}
	return string(b), ""
}

func clean(s string) string {
	s = reTag.ReplaceAllString(s, " ")
	s = strings.NewReplacer("&amp;", "&", "&lt;", "<", "&gt;", ">", "&quot;", `"`,
		"&#39;", "'", "&nbsp;", " ").Replace(s)
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 300 {
		s = s[:299] + "…"
	}
	return s
}
