package scraper

import (
	"strings"
	"testing"
)

const sampleAtRiskHTML = `<!DOCTYPE html>
<html>
<body>
<table class="table table-striped apps-table" id="delisted-apps">
<thead>
<tr>
<th><small>AppID</small></th>
<th><small>Name</small></th>
<th><small>Description</small></th>
<th><small>Released</small></th>
<th><small>Posted</small></th>
<th><small>Estimate</small></th>
<th><small>Diff</small></th>
</tr>
</thead>
<tbody>
<tr id='app-4266320' data-appid='4266320' data-state='2' data-itemtype='2' data-releasestate='prerelease'>
	<td data-sort='2'><a href='https://steamdb.info/app/4266320/'>4266320</a></td>
	<td><a href='https://steam-tracker.com/app/4266320/'>Injustice 3</a></td>
	<td title='Licensing agreements usually only last for a limited period of time.'><small>Licensing agreements usually only last for a limited period of time.</small></td>
	<td data-sort='2027-04-27'>04/2027</td>
	<td data-sort='2026-12-12 19:35:42'>12/2026</td>
	<td data-sort=''></td>
	<td data-sort='9999999'></td>
</tr>
<tr id='app-5324480' data-appid='5324480' data-state='1' data-itemtype='1' data-releasestate='released'>
	<td data-sort='1'><a href='https://steamdb.info/app/5324480/'>5324480</a></td>
	<td><a href='https://steam-tracker.com/app/5324480/'>Not Recommended Game</a></td>
	<td title='Not recommended reason'><small>Not recommended reason</small></td>
	<td data-sort='2026-01-01'>01/2026</td>
	<td data-sort='2026-10-01 00:00:00'>10/2026</td>
	<td data-sort=''></td>
	<td data-sort='9999999'></td>
</tr>
<tr id='app-4356430' data-appid='4356430' data-state='0' data-itemtype='0' data-releasestate='released'>
	<td data-sort='0'><a href='https://steamdb.info/app/4356430/'>4356430</a></td>
	<td><a href='https://steam-tracker.com/app/4356430/'>NBA 2K27</a></td>
	<td title='Online features and services are scheduled to be available until December 31, 2028.'>
		<a title='News archive' href='https://steam-tracker.com/news?appid=4356430'></a>
		<span><a title='Source URL' href='https://support.2k.com/hc/en-us/articles/33058906107667-2K-Online-Services-Status'></a></span>
		<span><a href='https://store.steampowered.com/app/4356430?curator_clanid=31857481'><small>Online features and services are scheduled to be available until December 31, 2028.</small></a></span>
	</td>
	<td data-sort='2026-09-03'><span><a href='https://steamcommunity.com/groups/games-at-risk/curation/app/4356430'>09/2026</a></span></td>
	<td data-sort='2026-09-28 01:13:48'><span><a href='https://steamcommunity.com/groups/games-at-risk/curation/app/4356430'>09/2026</a></span></td>
	<td data-sort='2028-12-31 00:00:00'><span><small>December 31, 2028</small></span></td>
	<td data-sort='746'><span><small>-746 days</small></span></td>
</tr>
<tr id='app-4227010' data-appid='4227010' data-state='0' data-itemtype='0' data-releasestate='released'>
	<td data-sort='0'><a href='https://steamdb.info/app/4227010/'>4227010</a></td>
	<td><a href='https://steam-tracker.com/app/4227010/'>Cave Of Treats</a></td>
	<td title='Free game. Will be removed from Steam on February 15, 2027.'>
		<span><a title='Source URL' href='https://steamcommunity.com/games/4227010/announcements/detail/698783859690440217'></a></span>
		<span><a href='https://store.steampowered.com/app/4227010?curator_clanid=31857481'><small>Free game. Will be removed from Steam on February 15, 2027.</small></a></span>
	</td>
	<td data-sort='2026-06-18'>06/2026</td>
	<td data-sort='2026-12-14 03:00:06'>12/2026</td>
	<td data-sort='2027-02-15 00:00:00'><small>February 15, 2027</small></td>
	<td data-sort='61'><small>-61 days</small></td>
</tr>
</tbody>
</table>
</body>
</html>`

func TestParseRecommendedHTML_FiltersOnlyRecommended(t *testing.T) {
	games, err := ParseRecommendedHTML(strings.NewReader(sampleAtRiskHTML))
	if err != nil {
		t.Fatalf("ParseRecommendedHTML failed: %v", err)
	}

	if len(games) != 2 {
		t.Fatalf("expected 2 recommended games, got %d", len(games))
	}

	nba := games[0]
	if nba.AppID != "4356430" || nba.Name != "NBA 2K27" {
		t.Errorf("unexpected first game: %+v", nba)
	}
	if nba.StoreURL != "https://store.steampowered.com/app/4356430" {
		t.Errorf("StoreURL = %q", nba.StoreURL)
	}
	if nba.SourceURL != "https://support.2k.com/hc/en-us/articles/33058906107667-2K-Online-Services-Status" {
		t.Errorf("SourceURL = %q", nba.SourceURL)
	}
	if nba.Estimate != "December 31, 2028" || nba.Diff != "-746 days" {
		t.Errorf("Estimate=%q Diff=%q", nba.Estimate, nba.Diff)
	}

	cave := games[1]
	if cave.AppID != "4227010" || cave.Name != "Cave Of Treats" {
		t.Errorf("unexpected second game: %+v", cave)
	}
}

func TestParseRecommendedHTML_ErrorsOnInvalidOrBlockedPage(t *testing.T) {
	cases := []struct {
		name string
		html string
	}{
		{
			name: "cloudflare challenge page",
			html: "<html><body><h1>Just a moment...</h1></body></html>",
		},
		{
			name: "empty table",
			html: "<html><body><table id='delisted-apps'><tbody></tbody></table></body></html>",
		},
		{
			name: "only non-recommended rows",
			html: `<html><body><table id='delisted-apps'><tbody>
				<tr data-appid='100' data-itemtype='1'><td>100</td><td>Foo</td><td>Bar</td></tr>
				<tr data-appid='200' data-itemtype='2'><td>200</td><td>Baz</td><td>Qux</td></tr>
			</tbody></table></body></html>`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseRecommendedHTML(strings.NewReader(tc.html)); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
