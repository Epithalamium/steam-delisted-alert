package readme

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/Epithalamium/steam-delisted-alert/internal/scraper"
	"github.com/Epithalamium/steam-delisted-alert/internal/store"
)

// Render generates the English Markdown content for README.md showing newly added
// Recommended at-risk Steam games with clickable Steam Store links.
func Render(snapshot store.NewAppsSnapshot) []byte {
	var buf bytes.Buffer

	updatedUTC := snapshot.UpdatedAt.UTC().Format("2006-01-02 15:04:05 UTC")

	fmt.Fprintf(&buf, "- **Last Updated**: `%s`\n", updatedUTC)
	fmt.Fprintf(&buf, "- **Newly Added**: `%d`\n", snapshot.Count)
	fmt.Fprintf(&buf, "- **Total Tracked**: `%d`\n\n", snapshot.TotalKnown)

	if len(snapshot.Games) == 0 {
		buf.WriteString("> No newly added games in this check.\n")
		return buf.Bytes()
	}

	buf.WriteString("| Game | AppID | Description | Estimate | Diff |\n")
	buf.WriteString("| --- | :---: | --- | :---: | :---: |\n")

	for _, g := range snapshot.Games {
		writeRow(&buf, g)
	}

	return buf.Bytes()
}

func writeRow(buf *bytes.Buffer, g scraper.Game) {
	storeURL := g.StoreURL
	if storeURL == "" {
		storeURL = fmt.Sprintf("https://store.steampowered.com/app/%s", g.AppID)
	}
	steamDBURL := g.SteamDBURL
	if steamDBURL == "" {
		steamDBURL = fmt.Sprintf("https://steamdb.info/app/%s/", g.AppID)
	}

	nameLink := fmt.Sprintf("[%s](%s)", escapeMarkdownLinkText(g.Name), storeURL)
	appIDLink := fmt.Sprintf("[%s](%s)", escapeMarkdownTableCell(g.AppID), steamDBURL)

	desc := escapeMarkdownTableCell(g.Description)
	if g.SourceURL != "" {
		if desc != "" {
			desc += " "
		}
		desc += fmt.Sprintf("([Source](%s))", g.SourceURL)
	}

	fmt.Fprintf(
		buf,
		"| %s | %s | %s | %s | %s |\n",
		nameLink,
		appIDLink,
		desc,
		fallbackDash(escapeMarkdownTableCell(g.Estimate)),
		fallbackDash(escapeMarkdownTableCell(g.Diff)),
	)
}

func escapeMarkdownTableCell(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "|", `\|`)
	return strings.TrimSpace(s)
}

func escapeMarkdownLinkText(s string) string {
	s = escapeMarkdownTableCell(s)
	s = strings.ReplaceAll(s, "[", `\[`)
	s = strings.ReplaceAll(s, "]", `\]`)
	return s
}

func fallbackDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
