package usdx

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mahalde/usdx-exporter/config"
	"github.com/mahalde/usdx-exporter/spotify"
	"github.com/rs/zerolog/log"
	"golang.org/x/net/html"
)

const (
	USDBBaseUrl         = "https://usdb.animux.de/"
	USDBLoginUrl        = USDBBaseUrl + "index.php?page=login"
	USDBSearchUrl       = USDBBaseUrl + "index.php?link=list"
	USDBViewDownloadUrl = USDBBaseUrl + "index.php?link=ziparchiv"
	USDBSaveDownloadUrl = USDBBaseUrl + "index.php?link=ziparchiv&save=1"
	USDBDownloadUrl     = USDBBaseUrl + "data/downloads/%s-playlist.zip"
	USDBLoginError      = "Login or Password invalid, please try again"
	USDBNoResultsFound  = "There are  0  results on  0 page(s)"
	USDBSongIDAttr      = "data-songid"
	USDBLastChangeAttr  = "data-lastchange"

	USDBSessionCookie    = "PHPSESSID"
	USDBCounterCookie    = "counter"
	USDBZipArchiveCookie = "ziparchiv"
)

var (
	usdbSearchPagesRegExp = regexp.MustCompile(`There are {2}\d+ {2}results on {2}(\d+) page\(s\)`)

	errUSDBTrackNotFound = errors.New("track not found on USDB")
)

type USDBTrack struct {
	ID         string
	LastChange time.Time
	Artist     string
	Title      string
}

func LoginToUSDB(cfg *config.Config) (sessionID string, err error) {
	client := &http.Client{
		Timeout: 2 * time.Second,
	}

	loginForm := url.Values{
		"user":  {cfg.UsdbUser},
		"pass":  {cfg.UsdbPass},
		"login": {"Login"},
	}

	res, err := client.PostForm(USDBLoginUrl, loginForm)
	if err != nil {
		err = fmt.Errorf("login request failed: %w", err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("login failed with status code: %d", res.StatusCode)
	}

	builder := new(strings.Builder)
	_, err = io.Copy(builder, res.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read response body: %w", err)
	}

	body := builder.String()
	if strings.Contains(body, USDBLoginError) {
		return "", errors.New("login failed: invalid username or password")
	}

	cookies := res.Cookies()
	for _, cookie := range cookies {
		if cookie.Name == USDBSessionCookie {
			return cookie.Value, nil
		}
	}

	return "", errors.New("login failed: session cookie not found")
}

func SearchForTracksOnUSDB(tracks []spotify.Track, sessionID string) []*USDBTrack {
	type searchResult struct {
		index int
		track *USDBTrack
		err   error
	}

	jobs := make(chan struct {
		index int
		track spotify.Track
	}, len(tracks))

	for i, track := range tracks {
		jobs <- struct {
			index int
			track spotify.Track
		}{i, track}
	}
	close(jobs)

	var wg sync.WaitGroup
	var mu sync.Mutex
	resultMap := make(map[int]searchResult)

	for i := 0; i < 5; i++ {
		wg.Go(func() {
			for job := range jobs {
				log.Info().Msgf("[%d/%d] Searching for track on USDB: %s - %s", job.index+1, len(tracks), strings.Join(job.track.Artists, ", "), job.track.Name)
				track, err := searchForTrackOnUSDB(job.track, sessionID)
				mu.Lock()
				resultMap[job.index] = searchResult{job.index, track, err}
				mu.Unlock()
			}
		})
	}

	wg.Wait()

	var usdbTracks []*USDBTrack
	var trackMap = make(map[string]*USDBTrack)

	for i, track := range tracks {
		result, ok := resultMap[i]
		if !ok {
			continue
		}
		if errors.Is(result.err, errUSDBTrackNotFound) {
			continue
		}
		if result.err != nil {
			log.Info().Msgf("Error searching for track %s: %v", track, result.err)
		} else {
			log.Info().Msgf("Found track on USDB: %s (ID: %s)", track, result.track.ID)
			trackMap[result.track.ID] = result.track
		}
	}
	for _, track := range trackMap {
		usdbTracks = append(usdbTracks, track)
	}

	return usdbTracks
}

func DownloadUSDBTracks(tracks []*USDBTrack, sessionID, username string) (zipFile []byte, err error) {
	client, err := createUSDBClient(sessionID)
	if err != nil {
		return nil, fmt.Errorf("failed to create USDB client: %w", err)
	}

	var trackIDs []string
	for _, track := range tracks {
		trackIDs = append(trackIDs, track.ID)
	}

	cookies := []*http.Cookie{
		{
			Name:  USDBZipArchiveCookie,
			Value: strings.Join(trackIDs, "|") + "|",
		},
		{
			Name:  USDBCounterCookie,
			Value: fmt.Sprintf("%d", len(trackIDs)),
		},
	}
	parsedUrl, err := url.Parse(USDBBaseUrl)
	if err != nil {
		return nil, fmt.Errorf("failed to parse URL: %w", err)
	}
	client.Jar.SetCookies(parsedUrl, cookies)

	_, err = client.Get(USDBViewDownloadUrl)
	if err != nil {
		return nil, fmt.Errorf("view download request failed: %w", err)
	}

	_, err = client.Get(USDBSaveDownloadUrl)
	if err != nil {
		return nil, fmt.Errorf("save download request failed: %w", err)
	}

	res, err := client.Get(fmt.Sprintf(USDBDownloadUrl, username))
	if err != nil {
		return nil, fmt.Errorf("download request failed: %w", err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download failed with status code: %d", res.StatusCode)
	}

	buffer := new(bytes.Buffer)
	_, err = io.Copy(buffer, res.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read download response body: %w", err)
	}

	return buffer.Bytes(), nil
}

func searchForTrackOnUSDB(track spotify.Track, sessionID string) (usdbTrack *USDBTrack, err error) {
	client, err := createUSDBClient(sessionID)
	if err != nil {
		return nil, fmt.Errorf("failed to create USDB client: %w", err)
	}

	for _, artist := range track.Artists {
		usdbTrack, err = performUSDBSearch(client, artist, track.Name)
		if errors.Is(err, errUSDBTrackNotFound) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("search failed for track %s: %w", track, err)
		}
		return usdbTrack, nil
	}

	return nil, errUSDBTrackNotFound
}

func createUSDBClient(sessionID string) (*http.Client, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create cookie jar: %w", err)
	}
	client := &http.Client{
		Timeout: 5 * time.Second,
		Jar:     jar,
	}
	cookies := []*http.Cookie{
		{
			Name:  USDBSessionCookie,
			Value: sessionID,
		},
	}
	parsedUrl, err := url.Parse(USDBBaseUrl)
	if err != nil {
		return nil, fmt.Errorf("failed to parse URL: %w", err)
	}
	client.Jar.SetCookies(parsedUrl, cookies)
	return client, nil
}

func performUSDBSearch(client *http.Client, artist, title string) (track *USDBTrack, err error) {
	searchForm := url.Values{
		"interpret": {artist},
		"title":     {title},
		"edition":   {""},
		"language":  {""},
		"genre":     {""},
		"user":      {""},
		"order":     {"views"},
		"ud":        {"desc"},
		"limit":     {"100"},
	}

	res, err := client.PostForm(USDBSearchUrl, searchForm)
	if err != nil {
		return nil, fmt.Errorf("search request failed: %w", err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("search failed with status code: %d", res.StatusCode)
	}

	builder := new(strings.Builder)
	_, err = io.Copy(builder, res.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read search response body: %w", err)
	}

	body := builder.String()
	if strings.Contains(body, USDBNoResultsFound) {
		return nil, errUSDBTrackNotFound
	}

	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("failed to parse HTML response: %w", err)
	}

	track, err = parseTrackFromHTML(doc, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to find track ID in search results: %w", err)
	}

	return
}

func parseTrackFromHTML(n *html.Node, track *USDBTrack) (*USDBTrack, error) {
	if track == nil {
		track = &USDBTrack{}
	}
	if n.Type == html.ElementNode && n.Data == "tr" {
		found := false
		for _, attr := range n.Attr {
			if attr.Key == USDBLastChangeAttr {
				i, err := strconv.ParseInt(attr.Val, 10, 64)
				if err != nil {
					track.LastChange = time.UnixMilli(1)
				} else {
					track.LastChange = time.Unix(i, 0)
				}
			} else if attr.Key == USDBSongIDAttr {
				track.ID = attr.Val
				found = true
			}
		}

		if found {
			track.Artist = n.FirstChild.FirstChild.Data
			track.Title = n.FirstChild.NextSibling.NextSibling.FirstChild.FirstChild.Data
			return track, nil
		}
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		trackID, err := parseTrackFromHTML(c, track)
		if err == nil {
			return trackID, nil
		}
	}
	return nil, errors.New("track ID not found in HTML")
}
