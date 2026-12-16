package readme

import (
	"bytes"
	"fmt"
	"strings"
	"time"

	"github.com/Epithalamium/steam-delisted-alert/internal/scraper"
	"github.com/Epithalamium/steam-delisted-alert/internal/store"
)

// Render generates the Markdown content for README.md showing newly added
// Recommended at-risk Steam games with direct clickable Steam Store links.
func Render(snapshot store.NewAppsSnapshot) []byte {
	var buf bytes.Buffer

	tz8 := time.FixedZone("UTC+8", 8*3600)
	updatedUTC := snapshot.UpdatedAt.UTC().Format("2006-01-02 15:04:05 UTC")
	updatedCST := snapshot.UpdatedAt.In(tz8).Format("2006-01-02 15:04:05 UTC+8")

	buf.WriteString("# Steam At-Risk Games Alert (Recommended)\n\n")
	buf.WriteString("每週自動從 [steam-tracker.com/apps/at-risk](https://steam-tracker.com/apps/at-risk) 拉取處於危險區的 Steam 遊戲列表，僅保留前端過濾中的 **Recommended** 項目，並與保留列表 (`data/known_apps.json`) 進行比對，**只保留本次新增的遊戲**。\n\n")

	buf.WriteString("## 更新狀態\n\n")
	fmt.Fprintf(&buf, "- **最後檢查時間**：`%s` (`%s`)\n", updatedCST, updatedUTC)
	fmt.Fprintf(&buf, "- **本次新增遊戲數**：`%d`\n", snapshot.Count)
	fmt.Fprintf(&buf, "- **保留列表累計追蹤**：`%d`\n", snapshot.TotalKnown)
	if snapshot.IsInitial {
		buf.WriteString("- **備註**：初次建立保留列表，以下為目前全部 Recommended 危險區遊戲；下次執行起將僅顯示新增項目。\n")
	}
	buf.WriteString("\n")

	buf.WriteString("## 新增危險區遊戲列表（點擊遊戲名稱直達 Steam 商店頁）\n\n")

	if len(snapshot.Games) == 0 {
		buf.WriteString("> 本次檢查無新增處於危險區的 Recommended 遊戲。\n\n")
	} else {
		buf.WriteString("| 遊戲名稱 (Steam 商店) | AppID | 說明 | 發售 | 發布 | 預估下架 | 剩餘 |\n")
		buf.WriteString("| --- | :---: | --- | :---: | :---: | :---: | :---: |\n")

		for _, g := range snapshot.Games {
			writeRow(&buf, g)
		}
		buf.WriteString("\n")
	}

	buf.WriteString("## 機制說明\n\n")
	buf.WriteString("- **過濾條件**：僅保留 `data-itemtype=\"0\"`（`Recommended`）的遊戲。\n")
	buf.WriteString("- **增量對比**：保留列表位於 [`data/known_apps.json`](data/known_apps.json)，最新一次新增結果位於 [`data/new_apps.json`](data/new_apps.json)。\n")
	buf.WriteString("- **失敗自動回滾 (Rollback)**：寫入任何檔案前會先備份原始內容並採用原子寫入，若抓取、解析、寫入或驗證階段發生任何錯誤，將自動還原所有檔案以避免數據丟失。\n")
	buf.WriteString("- **自動排程**：透過 GitHub Actions 每週自動執行，亦支援於 Actions 頁面手動觸發 (`workflow_dispatch`)。\n")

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
		desc += fmt.Sprintf("([來源](%s))", g.SourceURL)
	}

	fmt.Fprintf(
		buf,
		"| %s | %s | %s | %s | %s | %s | %s |\n",
		nameLink,
		appIDLink,
		desc,
		fallbackDash(escapeMarkdownTableCell(g.Released)),
		fallbackDash(escapeMarkdownTableCell(g.Posted)),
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
