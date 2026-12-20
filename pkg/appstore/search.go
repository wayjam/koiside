package appstore

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

type itunesSearchResponse struct {
	ResultCount int               `json:"resultCount"`
	Results     []itunesRawResult `json:"results"`
}

type itunesRawResult struct {
	TrackID                   int64     `json:"trackId"`
	BundleID                  string    `json:"bundleId"`
	TrackName                 string    `json:"trackName"`
	Version                   string    `json:"version"`
	Price                     float64   `json:"price"`
	ArtistName                string    `json:"artistName"`
	SellerName                string    `json:"sellerName"`
	Description               string    `json:"description"`
	AverageUserRating         float64   `json:"averageUserRating"`
	UserRatingCount           int64     `json:"userRatingCount"`
	ArtworkURL512             string    `json:"artworkUrl512"`
	ArtworkURL100             string    `json:"artworkUrl100"`
	ScreenshotURLs            []string  `json:"screenshotUrls"`
	MinimumOSVersion          string    `json:"minimumOsVersion"`
	FileSizeBytes             flexInt64 `json:"fileSizeBytes"`
	CurrentVersionReleaseDate string    `json:"currentVersionReleaseDate"`
	ReleaseDate               string    `json:"releaseDate"`
	ReleaseNotes              string    `json:"releaseNotes"`
	FormattedPrice            string    `json:"formattedPrice"`
	PrimaryGenreName          string    `json:"primaryGenreName"`
}

func (r itunesRawResult) toSoftware() Software {
	art := r.ArtworkURL512
	if art == "" {
		art = r.ArtworkURL100
	}
	relDate := r.CurrentVersionReleaseDate
	if relDate == "" {
		relDate = r.ReleaseDate
	}
	shots := r.ScreenshotURLs
	if shots == nil {
		shots = []string{}
	}
	return Software{
		ID:                r.TrackID,
		BundleID:          r.BundleID,
		Name:              r.TrackName,
		Version:           r.Version,
		Price:             r.Price,
		ArtistName:        r.ArtistName,
		SellerName:        r.SellerName,
		Description:       r.Description,
		AverageUserRating: r.AverageUserRating,
		UserRatingCount:   r.UserRatingCount,
		ArtworkURL:        art,
		ScreenshotURLs:    shots,
		MinimumOSVersion:  r.MinimumOSVersion,
		FileSizeBytes:     int64(r.FileSizeBytes),
		ReleaseDate:       relDate,
		ReleaseNotes:      r.ReleaseNotes,
		FormattedPrice:    r.FormattedPrice,
		PrimaryGenreName:  r.PrimaryGenreName,
	}
}

func (c *Client) searchBaseURL() string {
	if c != nil && c.SearchBase != "" {
		return strings.TrimRight(c.SearchBase, "/")
	}
	return "https://itunes.apple.com"
}

// SearchApps searches the public iTunes Store catalog for iOS/iPadOS software.
func (c *Client) SearchApps(ctx context.Context, term, country, entity string, limit int) ([]Software, error) {
	if strings.TrimSpace(term) == "" {
		return nil, nil
	}
	if country == "" {
		country = "US"
	}
	if entity == "" {
		entity = "software"
	}
	if limit <= 0 {
		limit = 25
	}
	q := url.Values{
		"term":    {term},
		"country": {strings.ToUpper(country)},
		"entity":  {entity},
		"media":   {"software"},
		"limit":   {strconv.Itoa(limit)},
	}
	resp, err := c.doAppleRequest(ctx, "GET", c.searchBaseURL()+"/search?"+q.Encode(), nil, nil, nil)
	if err != nil {
		return nil, err
	}
	if resp.Status != http.StatusOK {
		return nil, fmt.Errorf("appstore: search failed (HTTP %d)", resp.Status)
	}
	var parsed itunesSearchResponse
	if err := json.Unmarshal(resp.Body, &parsed); err != nil {
		return nil, fmt.Errorf("appstore: decode search results: %w", err)
	}
	out := make([]Software, 0, len(parsed.Results))
	for _, r := range parsed.Results {
		out = append(out, r.toSoftware())
	}
	return out, nil
}

// LookupApp looks up one app by bundleID or numeric App Store track ID.
func (c *Client) LookupApp(ctx context.Context, bundleID string, trackID int64, country string) (*Software, error) {
	if country == "" {
		country = "US"
	}
	q := url.Values{
		"country": {strings.ToUpper(country)},
	}
	if bundleID != "" {
		q.Set("bundleId", bundleID)
	} else if trackID > 0 {
		q.Set("id", strconv.FormatInt(trackID, 10))
	} else {
		return nil, fmt.Errorf("appstore: bundleID or trackID is required")
	}

	resp, err := c.doAppleRequest(ctx, "GET", c.searchBaseURL()+"/lookup?"+q.Encode(), nil, nil, nil)
	if err != nil {
		return nil, err
	}
	if resp.Status != http.StatusOK {
		return nil, fmt.Errorf("appstore: lookup failed (HTTP %d)", resp.Status)
	}
	var parsed itunesSearchResponse
	if err := json.Unmarshal(resp.Body, &parsed); err != nil {
		return nil, fmt.Errorf("appstore: decode lookup result: %w", err)
	}
	if parsed.ResultCount == 0 || len(parsed.Results) == 0 {
		return nil, nil
	}
	sw := parsed.Results[0].toSoftware()
	return &sw, nil
}

// Target describes a parsed App Store lookup input (App Store URL, id<digits>, track ID, or Bundle ID).
type Target struct {
	TrackID  int64
	BundleID string
	Country  string
}

var (
	appStoreTrackIDRe = regexp.MustCompile(`(?i)(?:^|/)id([1-9]\d*)(?:$|[^\d])`)
	bundleIDRe        = regexp.MustCompile(`^[A-Za-z0-9-]+(\.[A-Za-z0-9_-]+)+$`)
)

func parsePositiveDigits(s string) (int64, bool) {
	if s == "" {
		return 0, false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

// ParseAppStoreTarget parses an App Store URL (with or without scheme), "id<digits>",
// numeric track ID, or Bundle ID. Free-text search queries return an empty Target.
func ParseAppStoreTarget(raw string) Target {
	s := strings.TrimSpace(raw)
	if s == "" {
		return Target{}
	}
	if id, ok := parsePositiveDigits(s); ok {
		return Target{TrackID: id}
	}
	if strings.HasPrefix(strings.ToLower(s), "id") {
		if id, ok := parsePositiveDigits(s[2:]); ok {
			return Target{TrackID: id}
		}
	}
	parseCandidate := s
	lower := strings.ToLower(s)
	if !strings.Contains(s, "://") && (strings.HasPrefix(lower, "apps.apple.com/") || strings.HasPrefix(lower, "itunes.apple.com/")) {
		parseCandidate = "https://" + s
	}
	if u, err := url.Parse(parseCandidate); err == nil && u.Host != "" {
		host := strings.ToLower(u.Hostname())
		if host == "apps.apple.com" || host == "itunes.apple.com" || strings.HasSuffix(host, ".apple.com") {
			var t Target
			if m := appStoreTrackIDRe.FindStringSubmatch(u.Path); len(m) == 2 {
				if id, ok := parsePositiveDigits(m[1]); ok {
					t.TrackID = id
				}
			}
			if t.TrackID == 0 {
				if qID := strings.TrimSpace(u.Query().Get("id")); qID != "" {
					if id, ok := parsePositiveDigits(qID); ok {
						t.TrackID = id
					}
				}
			}
			segs := strings.Split(strings.Trim(u.Path, "/"), "/")
			if len(segs) > 0 && len(segs[0]) == 2 {
				if _, ok := CountryToStoreID(segs[0]); ok {
					t.Country = strings.ToUpper(segs[0])
				}
			}
			if t.TrackID > 0 {
				return t
			}
		}
	}
	if bundleIDRe.MatchString(s) {
		return Target{BundleID: s}
	}
	return Target{}
}
