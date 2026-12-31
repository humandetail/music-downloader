package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Result struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Artist  string `json:"artist"`
	Album   string `json:"album"`
	Stem    string `json:"stem"`
	Source  string `json:"source"`
	Track   string `json:"track"`
	Picture string `json:"picture"`
	Lyric   string `json:"lyric"`
	Artwork string `json:"artwork"`
}

var invalidName = regexp.MustCompile(`[\\/:*?"<>|\x00-\x1f]`)

func filename(name string) string {
	name = invalidName.ReplaceAllString(name, "_")
	return cmp.Or(strings.Trim(strings.ToValidUTF8(name[:min(len(name), 230)], ""), " ."), "untitled")
}

var client = &http.Client{Timeout: 4 * time.Minute}

const gdEndpoint = "https://music-api.gdstudio.xyz/api.php"

var gdLimit struct {
	sync.Mutex
	next time.Time
}
var health sync.Map

func (d *Desktop) Health() map[string]string {
	status := map[string]string{}
	health.Range(func(k, v any) bool { status[k.(string)] = v.(string); return true })
	return status
}
func request(ctx context.Context, link string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", link, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 Safari/605.1.15")
	if strings.HasSuffix(req.URL.Hostname(), ".163.com") || strings.HasSuffix(req.URL.Hostname(), ".126.net") {
		req.Header.Set("Referer", "https://music.163.com/")
	}
	return req, nil
}
func waitGD(ctx context.Context) error {
	gdLimit.Lock()
	defer gdLimit.Unlock()
	if wait := time.Until(gdLimit.next); wait > 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
	gdLimit.next = time.Now().Add(6100 * time.Millisecond)
	return nil
}

var gdTags = regexp.MustCompile(`<[^>]*>`)
var gdList = regexp.MustCompile(`(当前可用音乐源|source *[:：] *音乐源.{0,24}?参数值) *[:：]? *([a-zA-Z][a-zA-Z0-9_-]*(?: *[、,，] *[a-zA-Z][a-zA-Z0-9_-]*)*)`)

func parseGDSources(page string) (map[string]bool, error) {
	text := html.UnescapeString(gdTags.ReplaceAllString(page, " "))
	text = strings.Join(strings.Fields(text), " ")
	text = strings.NewReplacer("（默认）", "", "(默认)", "").Replace(text)
	sources := map[string]bool{}
	var available, catalogue bool
	for _, list := range gdList.FindAllStringSubmatch(text, -1) {
		open := list[1] == "当前可用音乐源"
		for _, id := range strings.FieldsFunc(strings.ToLower(list[2]), func(r rune) bool { return strings.ContainsRune(" 、,，", r) }) {
			if id == "auto" || id == "direct" || id == "constructor" {
				continue
			}
			sources[id] = sources[id] || open
			available = available || open
			catalogue = catalogue || !open
		}
	}
	if !available || !catalogue {
		return nil, errors.New("无法识别 GD 音源名单")
	}
	return sources, nil
}

func (d *Desktop) GDSources(refresh bool) (map[string]bool, error) {
	const key = "gdSources"
	if !refresh {
		raw, err := d.read(key)
		if err != nil || raw == "" {
			return map[string]bool{}, err
		}
		var saved map[string]bool
		err = json.Unmarshal([]byte(raw), &saved)
		return saved, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 18*time.Second)
	defer cancel()
	if err := waitGD(ctx); err != nil {
		return nil, err
	}
	req, err := request(ctx, gdEndpoint)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GD 返回 %s", resp.Status)
	}
	page, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	sources, err := parseGDSources(string(page))
	if err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(sources)
	return sources, d.Remember(key, string(raw))
}

func api(ctx context.Context, source, kind, id string, args url.Values, output any) (err error) {
	if args == nil {
		args = url.Values{}
	}
	endpoint := gdEndpoint
	if source == "direct" {
		endpoint = "https://music.163.com/api/" + kind
		if id != "" {
			args.Set("id", id)
		}
	} else {
		if err := waitGD(ctx); err != nil {
			return err
		}
		args.Set("source", source)
		args.Set("types", kind)
		if id != "" {
			args.Set("id", id)
		}
	}
	defer func() {
		if ctx.Err() == nil {
			if err != nil {
				health.Store(source, "请求失败")
			} else {
				health.Store(source, "可连接")
			}
		}
	}()
	timeout, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()
	req, err := request(timeout, endpoint+"?"+args.Encode())
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("音源返回 %s", resp.Status)
	}
	decoder := json.NewDecoder(io.LimitReader(resp.Body, 16<<20))
	decoder.UseNumber()
	if err = decoder.Decode(output); err != nil {
		return errors.New("音源返回格式错误")
	}
	return nil
}

var playlistID = regexp.MustCompile(`(?:^|[?&]id=|/playlist/)([0-9]+)`)

func field(row map[string]any, keys ...string) string {
	for _, key := range keys {
		switch v := row[key].(type) {
		case string:
			if v != "" {
				return v
			}
		case json.Number:
			return v.String()
		case map[string]any:
			return field(v, "name")
		case []any:
			names := []string{}
			for _, artist := range v {
				if m, ok := artist.(map[string]any); ok {
					names = append(names, field(m, "name"))
				} else {
					names = append(names, fmt.Sprint(artist))
				}
			}
			return strings.Join(names, ", ")
		}
	}
	return ""
}
func find(ctx context.Context, source, mode, query string, page int) ([]Result, error) {
	var data any
	var err error
	if mode == "playlist" {
		match := playlistID.FindStringSubmatch(query)
		if match == nil {
			return nil, errors.New("请输入歌单 ID 或分享链接")
		}
		if source == "direct" {
			return directPlaylist(ctx, match[1])
		}
		err = api(ctx, source, "playlist", match[1], nil, &data)
	} else if source == "direct" {
		err = api(ctx, source, "search/get/web", "", url.Values{"s": {query}, "type": {"1"}, "limit": {"30"}, "offset": {strconv.Itoa((page - 1) * 30)}}, &data)
	} else {
		err = api(ctx, source, "search", "", url.Values{"name": {query}, "count": {"30"}, "pages": {strconv.Itoa(page)}}, &data)
	}
	if err != nil {
		return nil, err
	}
	for {
		m, ok := data.(map[string]any)
		if !ok {
			break
		}
		if code := field(m, "code"); code != "" && code != "200" && code != "0" {
			return nil, fmt.Errorf("音源拒绝请求 %s", code)
		}
		data = nil
		for _, key := range []string{"result", "playlist", "songs", "tracks", "data"} {
			if m[key] != nil {
				data = m[key]
				break
			}
		}
		if data == nil {
			return nil, errors.New("音源没有返回歌曲列表")
		}
	}
	rows, _ := data.([]any)
	return songResults(source, rows), nil
}

func songResults(source string, rows []any) []Result {
	out := []Result{}
	seen := map[string]bool{}
	for _, item := range rows {
		row, _ := item.(map[string]any)
		track := field(row, "id", "url_id", "songmid")
		title := field(row, "name", "title")
		if track == "" || title == "" || seen[track] {
			continue
		}
		seen[track] = true
		artist := field(row, "artist", "artists", "ar")
		album, _ := row["album"].(map[string]any)
		if album == nil {
			album, _ = row["al"].(map[string]any)
		}
		out = append(out, Result{source + ":" + track, title, artist, field(row, "album", "al"), filename(title + " - " + artist), source, track, field(row, "pic_id"), cmp.Or(field(row, "lyric_id"), track), field(album, "picUrl")})
	}
	return out
}

func directPlaylist(ctx context.Context, id string) ([]Result, error) {
	var detail struct {
		Code     int
		Playlist *struct {
			Tracks     []any
			TrackIDs   []struct{ ID json.Number }
			TrackCount int
		}
	}
	if err := api(ctx, "direct", "v6/playlist/detail", id, url.Values{"n": {"1000"}, "s": {"0"}}, &detail); err != nil {
		return nil, err
	}
	p := detail.Playlist
	if p == nil || detail.Code != 200 {
		return nil, fmt.Errorf("无法读取歌单（%d）", detail.Code)
	}
	rows := songResults("direct", p.Tracks)
	byID := make(map[string]Result, len(p.TrackIDs))
	for _, song := range rows {
		byID[song.Track] = song
	}
	var missing []string
	for _, track := range p.TrackIDs {
		key := track.ID.String()
		if key != "" && byID[key].Track == "" {
			missing = append(missing, key)
		}
	}
	for batch := range slices.Chunk(missing, 100) {
		var data struct {
			Songs []any
			Code  int
		}
		args := url.Values{"ids": {"[" + strings.Join(batch, ",") + "]"}}
		err := api(ctx, "direct", "song/detail", "", args, &data)
		if err != nil || data.Code != 200 {
			if len(byID) == 0 {
				if err != nil {
					return nil, err
				}
				return nil, fmt.Errorf("无法读取歌曲信息（%d）", data.Code)
			}
			break
		}
		for _, song := range songResults("direct", data.Songs) {
			byID[song.Track] = song
		}
	}
	if len(p.TrackIDs) > 0 {
		ordered := make([]Result, 0, len(byID))
		for _, track := range p.TrackIDs {
			key := track.ID.String()
			if song, ok := byID[key]; ok {
				ordered = append(ordered, song)
				delete(byID, key)
			}
		}
		for _, song := range rows {
			if _, ok := byID[song.Track]; ok {
				ordered = append(ordered, song)
			}
		}
		rows = ordered
	}
	if total := max(p.TrackCount, len(p.TrackIDs)); len(rows) < total {
		health.Store("direct", fmt.Sprintf("已加载 %d/%d 首", len(rows), total))
	}
	return rows, nil
}
func (d *Desktop) Search(source, mode, query string, page int) ([]Result, error) {
	if source != "auto" {
		return find(context.Background(), source, mode, query, page)
	}
	rows, err := find(context.Background(), "direct", mode, query, page)
	if err == nil && len(rows) > 0 {
		return rows, nil
	}
	return find(context.Background(), "netease", mode, query, page)
}
func (r Result) link(ctx context.Context, rate string) (string, string, error) {
	if r.Source == "direct" {
		return "https://music.163.com/song/media/outer/url?id=" + url.QueryEscape(r.Track) + ".mp3", "", nil
	}
	var info map[string]any
	err := api(ctx, r.Source, "url", r.Track, url.Values{"br": {rate}}, &info)
	if err != nil {
		return "", "", err
	}
	if field(info, "url") == "" {
		return "", "", errors.New("暂无可用音频")
	}
	return field(info, "url"), field(info, "br"), nil
}
func (d *Desktop) Preview(song Result) (string, error) {
	ctx := context.Background()
	link, _, err := song.link(ctx, "128")
	if err != nil {
		return "", err
	}
	if song.Source != "direct" {
		return link, nil
	}
	req, err := request(ctx, link)
	if err != nil {
		return "", err
	}
	req.Header.Set("Range", "bytes=0-3")
	resp, err := client.Do(req)
	if err == nil {
		defer resp.Body.Close()
		if resp.StatusCode/100 == 2 && strings.HasPrefix(resp.Header.Get("Content-Type"), "audio/") {
			return resp.Request.URL.String(), nil
		}
	}
	song.Source = "netease"
	link, _, err = song.link(ctx, "128")
	return link, err
}
func matchTrack(ctx context.Context, song Result, source string) (Result, error) {
	rows, err := find(ctx, source, "song", song.Title+" "+song.Artist, 1)
	if err != nil {
		return Result{}, err
	}
	for _, candidate := range rows {
		if strings.EqualFold(candidate.Title, song.Title) && strings.EqualFold(candidate.Artist, song.Artist) {
			return candidate, nil
		}
	}
	return Result{}, errors.New("没有同名且歌手一致的结果")
}
