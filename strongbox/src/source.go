package strongbox

import (
	"bw/core"
	"bw/http_utils"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"

	mapset "github.com/deckarep/golang-set/v3"
)

// addon hosts: where addons are found by URL and where their updates come from.

// what a host needs to know to list an addon's updates.
type ExpandRequest struct {
	SourceID string
	ItemID   string // the result messages are about. empty when the addon is not one yet

	// the game tracks the addon is known to support, from the catalogue or from the nfo
	// data written when it was installed. a host that reports no game tracks of its own,
	// such as wowinterface, uses these.
	KnownGameTracks mapset.Set[GameTrackID]
}

// an addon host.
type AddonSource interface {
	// returns the source ID named by the URL `raw_url` on this host, and `true`, or
	// `false` when the URL does not name an addon on this host.
	ParseURL(raw_url string) (string, bool)

	// returns the URL of the web page of the addon `source_id`, the opposite of `ParseURL`.
	WebURL(source_id string) string

	// returns the addon `source_id` described as a catalogue entry.
	// returns an error when it cannot be found or has nothing to install.
	FindAddon(app *core.App, source_id string) (CatalogueAddon, error)

	// returns the updates available for the addon in `req`, newest first.
	ExpandSummary(app *core.App, req ExpandRequest) ([]SourceUpdate, error)

	// returns the hosts this source's API, downloads and download redirects use.
	Hosts() []string
}

// the hosts updates can come from, by source.
// a map: a source names exactly one host.
var SOURCE_MAP = map[Source]AddonSource{
	SOURCE_GITHUB: &GithubAPI{},
	SOURCE_GITLAB: &GitlabAPI{},
	SOURCE_WOWI:   &WowinterfaceAPI{},
}

// the hosts URLs are tried against, in order.
var SOURCE_ORDER = []Source{SOURCE_GITHUB, SOURCE_GITLAB, SOURCE_WOWI}

// the hosts of the default catalogue locations.
var CATALOGUE_HOSTS = []string{"raw.githubusercontent.com"}

// returns every host strongbox may contact, sorted.
// the list is fixed in the application and never taken from catalogues or host responses.
func AllowedHosts() []string {
	host_set := mapset.NewSet(CATALOGUE_HOSTS...)
	host_set.Add(GITHUB_API_HOST) // checking for a newer strongbox
	for _, host := range SOURCE_MAP {
		host_set.Append(host.Hosts()...)
	}
	host_list := host_set.ToSlice()
	slices.Sort(host_list)
	return host_list
}

// returns nil when `raw_url` uses HTTPS and names one of `host_list`, otherwise an error
// naming the URL and the reason.
func url_allowed(host_list []string, raw_url string) error {
	u, err := url.Parse(raw_url)
	if err != nil {
		return fmt.Errorf("%w: %v", http_utils.ErrEgressRefused, err)
	}
	policy := http_utils.NewEgressPolicy()
	policy.AllowHosts(host_list...)
	return policy.Check(u)
}

// returns nil when `raw_url` uses HTTPS and names one of the hosts of `source`, otherwise
// an error naming the URL and the reason.
// a URL taken from one host's response may then never send strongbox to another host.
func download_url_allowed(source Source, raw_url string) error {
	host, err := addon_source(source)
	if err != nil {
		return err
	}
	return url_allowed(host.Hosts(), raw_url)
}

// returns `true` when every URL in `url_list` that is not empty is on a host of `source`.
// a URL that is not is logged at WARN about the addon in `req`, with the asset `name` and
// the URL's host: the host's response points somewhere strongbox does not go.
// used before assets are classified, so an asset that will not be downloaded cannot change
// how the others are classified.
func downloads_allowed(source Source, req ExpandRequest, name string, url_list ...string) bool {
	for _, raw_url := range url_list {
		if raw_url == "" {
			continue
		}
		if err := download_url_allowed(source, raw_url); err != nil {
			host := ""
			if u, parse_err := url.Parse(raw_url); parse_err == nil {
				host = u.Hostname()
			}
			slog.Warn("excluding asset, its download is not on a host of its source", core.About(req.ItemID),
				"source", source, "source-id", req.SourceID, "asset", name, "host", host, "error", err)
			return false
		}
	}
	return true
}

// returns the updates in `sul` whose download URL belongs to `source`.
// each excluded update is logged at WARN about the addon in `req`, with the URL's host:
// the host's response points somewhere strongbox does not go.
func keep_allowed_downloads(source Source, req ExpandRequest, sul []SourceUpdate) []SourceUpdate {
	kept := []SourceUpdate{}
	for _, su := range sul {
		if err := download_url_allowed(source, su.DownloadURL); err != nil {
			host := ""
			if u, parse_err := url.Parse(su.DownloadURL); parse_err == nil {
				host = u.Hostname()
			}
			slog.Warn("excluding update, its download is not on a host of its source", core.About(req.ItemID),
				"source", source, "source-id", req.SourceID, "asset", su.AssetName, "host", host, "error", err)
			continue
		}
		kept = append(kept, su)
	}
	return kept
}

var ErrUnsupportedSource = errors.New("unsupported source")
var ErrNotFound = errors.New("not found")

// returns the host for `source`, or an error wrapping `ErrUnsupportedSource`.
func addon_source(source Source) (AddonSource, error) {
	host, present := SOURCE_MAP[source]
	if !present {
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedSource, source)
	}
	return host, nil
}

// the forms of addon URL the user can install from, for telling them when a URL is refused.
const ACCEPTED_URL_FORMS = "accepted URLs look like: https://github.com/owner/repository, https://gitlab.com/group/project, " +
	"https://www.wowinterface.com/downloads/info12345-Name.html"

// returns the source and source ID named by `raw_url`, or an error explaining which URLs
// are accepted.
// clj: `catalogue.clj/parse-user-string`
func ParseAddonURL(raw_url string) (Source, string, error) {
	raw_url = strings.TrimSpace(raw_url)
	host_name := ""
	if u, err := url.Parse(with_scheme(raw_url)); err == nil {
		host_name = strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	}
	if strings.Contains(host_name, "curseforge") || strings.Contains(host_name, "tukui") {
		return "", "", fmt.Errorf("%w: %s no longer exists as a host for addons. %s", ErrUnsupportedSource, host_name, ACCEPTED_URL_FORMS)
	}
	for _, source := range SOURCE_ORDER {
		if source_id, ok := SOURCE_MAP[source].ParseURL(raw_url); ok {
			return source, source_id, nil
		}
	}
	return "", "", fmt.Errorf("unrecognised addon URL %q. %s", raw_url, ACCEPTED_URL_FORMS)
}

// returns `raw_url` with an https scheme when it has none.
func with_scheme(raw_url string) string {
	if strings.Contains(raw_url, "://") {
		return raw_url
	}
	return "https://" + strings.TrimPrefix(raw_url, "//")
}

// returns the updates for `source`/`source_id`. an unsupported source is an error
// wrapping `ErrUnsupportedSource`.
func ExpandSummary(app *core.App, source Source, req ExpandRequest) ([]SourceUpdate, error) {
	host, err := addon_source(source)
	if err != nil {
		return []SourceUpdate{}, err
	}
	return host.ExpandSummary(app, req)
}

// returns the game tracks `a` is known to support: its catalogue entry's, else the game
// track it was installed under, else none.
func known_game_tracks(a Addon) mapset.Set[GameTrackID] {
	if a.CatalogueAddon != nil && len(a.CatalogueAddon.GameTrackIDList) > 0 {
		return mapset.NewSet(a.CatalogueAddon.GameTrackIDList...)
	}
	if a.NFO != nil && a.NFO.InstalledGameTrackID != "" {
		return mapset.NewSet(a.NFO.InstalledGameTrackID)
	}
	return mapset.NewSet[GameTrackID]()
}

// returns the request to list the updates for `a`.
func expand_request(a Addon) ExpandRequest {
	req := ExpandRequest{SourceID: a.SourceID, KnownGameTracks: known_game_tracks(a)}
	if a.AddonsDir != nil {
		req.ItemID = addon_result_id(a.AddonsDir.Path, a)
	}
	return req
}

// returns the request to list the updates for the catalogue entry `ca`.
func expand_request_for(ca CatalogueAddon) ExpandRequest {
	return ExpandRequest{SourceID: string(ca.SourceID), ItemID: catalogue_addon_id(ca), KnownGameTracks: mapset.NewSet(ca.GameTrackIDList...)}
}

// --- http

// returns an error describing a failed response `resp` from `host` in terms the user can
// act on, or nil for a 2xx response.
// clj: `http.clj/http-error`
func response_error(resp *http_utils.ResponseWrapper, host string) error {
	if resp == nil || resp.Response == nil {
		return fmt.Errorf("%s: no response", host)
	}
	status := resp.StatusCode
	switch {
	case status >= 200 && status < 300:
		return nil
	case status == http.StatusNotFound:
		return fmt.Errorf("%w: %s responded with HTTP 404", ErrNotFound, host)
	case status == http.StatusForbidden && host == "github" && resp.Header.Get("X-RateLimit-Remaining") == "0":
		return errors.New("github: we've exceeded our request quota and have been blocked for an hour. setting GITHUB_TOKEN before starting strongbox raises the quota")
	case status == http.StatusTooManyRequests:
		return fmt.Errorf("%s: too many requests, try again later", host)
	case status >= 500:
		return fmt.Errorf("%s: the host is having problems (HTTP %d), try again later", host, status)
	default:
		return fmt.Errorf("%s: unexpected response, HTTP %d", host, status)
	}
}

// returns the body of `url` from `host`, or an error for a failed request or response.
func download_ok(app *core.App, url string, host string, headers map[string]string, max_size int64) ([]byte, error) {
	resp, err := app.Download(url, headers, max_size)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", host, err)
	}
	if resp.Response != nil {
		if err := response_error(resp, host); err != nil {
			return nil, err
		}
	}
	return resp.Bytes, nil
}

// returns the game tracks in `set`, in the order they are offered to the user.
func sorted_game_tracks(set mapset.Set[GameTrackID]) []GameTrackID {
	out := []GameTrackID{}
	for _, gt := range GAME_TRACK_LIST {
		if set.Contains(gt.ID) {
			out = append(out, gt.ID)
		}
	}
	return out
}

// returns `true` when `list` holds a release for one of `game_tracks`.
func has_release_for(list []SourceUpdate, game_tracks []GameTrackID) bool {
	return slices.ContainsFunc(list, func(su SourceUpdate) bool {
		return slices.ContainsFunc(game_tracks, func(gt GameTrackID) bool { return su.GameTrackIDSet.Contains(gt) })
	})
}
