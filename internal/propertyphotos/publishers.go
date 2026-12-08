package propertyphotos

import (
	"context"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"

	"golang.org/x/net/html"
)

//go:embed seeds/*.json
var manifests embed.FS

type commonsSeed struct {
	File, SHA1, Name, Address, City, State, ZIP string
	Identity                                    string `json:"identity_text"`
	Evidence                                    string `json:"address_evidence"`
	PropertyKey                                 string `json:"property_key"`
}

const commonsAPI = "https://commons.wikimedia.org/w/api.php"
const agent = "RentSay/1.0 (https://github.com/Salanuh77/landlord-atlas; rental property photo attribution)"

func Publishers() []Publisher {
	files, _ := fs.Glob(manifests, "seeds/*.json")
	var sources []Publisher
	for _, file := range files {
		id := strings.TrimSuffix(path.Base(file), ".json")
		sources = append(sources, Publisher{ID: "wikimedia-commons-" + id, Fetch: func(ctx context.Context, client *http.Client) ([]Candidate, error) {
			data, err := manifests.ReadFile(file)
			if err != nil {
				return nil, err
			}
			var seeds []commonsSeed
			if err = json.Unmarshal(data, &seeds); err != nil {
				return nil, fmt.Errorf("%s: %w", file, err)
			}
			return loadCommons(ctx, client, commonsAPI, seeds)
		}})
	}
	return sources
}

type commonsInfo struct {
	SHA1, Mime, ThumbURL, DescriptionURL string
	ExtMetadata                          map[string]struct{ Value string }
}
type commonsPage struct {
	Title            string
	PageID           int
	Missing, Invalid bool
	ImageInfo        []commonsInfo
}

func loadCommons(ctx context.Context, client *http.Client, endpoint string, seeds []commonsSeed) ([]Candidate, error) {
	checked := make(map[string]bool, len(seeds))
	list := make([]Candidate, 0, len(seeds))
	for batch := range slices.Chunk(seeds, 20) {
		titles := make([]string, 0, len(batch))
		for _, seed := range batch {
			hash, err := hex.DecodeString(seed.SHA1)
			if err != nil || len(hash) != 20 || seed.Identity == "" || seed.Address == "" || !strings.HasPrefix(seed.File, "File:") || checked[seed.File] {
				return nil, fmt.Errorf("invalid or duplicate reviewed file: %q", seed.File)
			}
			checked[seed.File] = true
			titles = append(titles, seed.File)
		}
		response, err := queryCommons(ctx, client, endpoint, titles)
		if err != nil {
			return nil, err
		}
		for _, seed := range batch {
			p, ok := response[seed.File]
			if !ok {
				return nil, fmt.Errorf("Commons omitted %q from its response", seed.File)
			}
			if p.Missing || p.Invalid {
				continue
			}
			if p.PageID <= 0 || len(p.ImageInfo) != 1 {
				return nil, fmt.Errorf("incomplete image information for %q", seed.File)
			}
			if item, eligible := commonsCandidate(seed, p); eligible {
				list = append(list, item)
			}
		}
	}
	return list, nil
}

func queryCommons(ctx context.Context, client *http.Client, endpoint string, titles []string) (map[string]commonsPage, error) {
	q := url.Values{"action": {"query"}, "format": {"json"}, "formatversion": {"2"}, "titles": {strings.Join(titles, "|")}, "prop": {"imageinfo"}, "iiprop": {"url|mime|sha1|extmetadata"}, "iiurlwidth": {"960"}, "iiextmetadatafilter": {"Artist|Attribution|ImageDescription|LicenseShortName|LicenseUrl|Restrictions"}, "maxlag": {"5"}}
	data, err := requestCommons(ctx, client, endpoint, q)
	if err != nil {
		return nil, err
	}
	if len(data.Continue) > 0 || len(data.Query.Pages) != len(titles) {
		return nil, fmt.Errorf("incomplete Commons title batch")
	}
	pages := make(map[string]commonsPage, len(titles))
	for _, p := range data.Query.Pages {
		pages[p.Title] = p
	}
	return pages, nil
}

type commonsResponse struct {
	Query         struct{ Pages []commonsPage }
	Error         *struct{ Code string }
	Continue      map[string]string
	BatchComplete bool
}

func requestCommons(ctx context.Context, client *http.Client, endpoint string, q url.Values) (commonsResponse, error) {
	var out commonsResponse
	req, err := http.NewRequestWithContext(ctx, "GET", endpoint+"?"+q.Encode(), nil)
	if err != nil {
		return out, err
	}
	req.Header.Set("User-Agent", agent)
	res, err := client.Do(req)
	if err != nil {
		return out, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return out, fmt.Errorf("Commons HTTP %d", res.StatusCode)
	}
	const maxBytes = 4 << 20
	b, err := io.ReadAll(io.LimitReader(res.Body, maxBytes+1))
	if err != nil {
		return out, err
	}
	if len(b) > maxBytes {
		return out, fmt.Errorf("Commons response exceeded limit")
	}
	if err = json.Unmarshal(b, &out); err != nil {
		return out, err
	}
	if out.Error != nil {
		return out, fmt.Errorf("Commons API error: %s", out.Error.Code)
	}
	return out, nil
}

// Commons returns HTML for artist, attribution and multilingual descriptions.
// Only text is retained. Publisher-provided markup is never rendered in the application.
func metadataText(raw string) string {
	t := html.NewTokenizer(strings.NewReader(raw))
	var words []string
	for {
		switch t.Next() {
		case html.ErrorToken:
			return strings.Join(strings.Fields(strings.Join(words, " ")), " ")
		case html.TextToken:
			words = append(words, string(t.Text()))
		}
	}
}

func commonsURL(raw string, hosts ...string) (*url.URL, bool) {
	u, err := url.ParseRequestURI(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || !slices.Contains(hosts, u.Host) {
		return nil, false
	}
	u.RawQuery = ""
	u.Fragment = ""
	return u, true
}

func creativeCommons(name, raw string) (string, bool) {
	// Older Commons records link the localized CC deed via HTTP.
	raw = strings.Replace(raw, "http://creativecommons.org/", "https://creativecommons.org/", 1)
	u, ok := commonsURL(raw, "creativecommons.org")
	if !ok {
		return "", false
	}
	p := strings.Trim(u.Path, "/")
	if suffix := path.Base(p); suffix == "deed" || strings.HasPrefix(suffix, "deed.") {
		p = path.Dir(p)
		u.Path = "/" + p + "/"
	}
	if name == "CC0" && p == "publicdomain/zero/1.0" {
		return u.String(), true
	}
	parts := strings.Split(p, "/")
	if len(parts) != 3 || parts[0] != "licenses" || !slices.Contains([]string{"1.0", "2.0", "2.5", "3.0", "4.0"}, parts[2]) {
		return "", false
	}
	if (parts[1] != "by" && parts[1] != "by-sa") || name != "CC "+strings.ToUpper(parts[1])+" "+parts[2] {
		return "", false
	}
	return u.String(), true
}

func commonsCandidate(seed commonsSeed, page commonsPage) (Candidate, bool) {
	info := page.ImageInfo[0]
	digest, err := hex.DecodeString(info.SHA1)
	if err != nil || len(digest) != 20 {
		return Candidate{}, false
	}
	meta := func(k string) string { return metadataText(info.ExtMetadata[k].Value) }
	identity := strings.ToLower(seed.Identity)
	description := strings.ToLower(meta("ImageDescription") + " " + page.Title)
	// Removing a file, replacing its bytes or withdrawing the reuse/identity
	// evidence makes the successful snapshot ineligible for publication.
	if info.SHA1 != seed.SHA1 || info.Mime != "image/jpeg" || !strings.Contains(description, identity) || meta("Restrictions") != "" {
		return Candidate{}, false
	}
	license := meta("LicenseShortName")
	licenseURL, ok := creativeCommons(license, meta("LicenseUrl"))
	if !ok {
		return Candidate{}, false
	}
	image, ok := commonsURL(info.ThumbURL, "upload.wikimedia.org", "thumb.wikimedia.org")
	if !ok || !strings.HasPrefix(image.Path, "/wikipedia/commons/thumb/") {
		return Candidate{}, false
	}
	source, ok := commonsURL(info.DescriptionURL, "commons.wikimedia.org")
	if !ok || !strings.HasPrefix(source.Path, "/wiki/File:") {
		return Candidate{}, false
	}
	by := meta("Attribution")
	if by == "" {
		by = meta("Artist")
	}
	if by == "" {
		return Candidate{}, false
	}
	return Candidate{Key: fmt.Sprintf("commons:%d", page.PageID), PropertyKey: seed.PropertyKey, Address: seed.Address, City: seed.City, State: seed.State, ZIP: seed.ZIP, URL: image.String(), SourceURL: source.String(), AddressEvidenceURL: seed.Evidence, License: license, LicenseURL: licenseURL, Attribution: by, Caption: seed.Name}, true
}
