package source

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/emersion/go-ical"
	"github.com/emersion/go-webdav"
	"github.com/emersion/go-webdav/caldav"

	"github.com/tvooo/timnl/internal/config"
)

// calendars connects to a CalDAV account and lists its calendars.
func calendars(ctx context.Context, c config.DAV) (*caldav.Client, []caldav.Calendar, error) {
	httpc := webdav.HTTPClientWithBasicAuth(http.DefaultClient, c.Username, c.Password)
	home, err := calendarHome(ctx, httpc, c.URL)
	if err != nil {
		return nil, nil, err
	}
	client, err := caldav.NewClient(httpc, home.Scheme+"://"+home.Host)
	if err != nil {
		return nil, nil, err
	}
	cals, err := client.FindCalendars(ctx, home.Path)
	if err != nil {
		return nil, nil, fmt.Errorf("listing calendars: %w", err)
	}
	return client, cals, nil
}

// calendarHome finds the account's calendar home. go-webdav keeps only the
// path of discovered hrefs, but iCloud serves the home from another host.
func calendarHome(ctx context.Context, httpc webdav.HTTPClient, endpoint string) (*url.URL, error) {
	base, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	principal, err := propfindHref(ctx, httpc, base, "DAV:", "current-user-principal")
	if err != nil {
		return nil, err
	}
	return propfindHref(ctx, httpc, principal, "urn:ietf:params:xml:ns:caldav", "calendar-home-set")
}

// propfindHref reads a property holding an href, resolved against u.
func propfindHref(ctx context.Context, httpc webdav.HTTPClient, u *url.URL, space, name string) (*url.URL, error) {
	body := fmt.Sprintf(`<?xml version="1.0"?><d:propfind xmlns:d="DAV:" xmlns:p=%q><d:prop><p:%s/></d:prop></d:propfind>`, space, name)
	req, err := http.NewRequestWithContext(ctx, "PROPFIND", u.String(), strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Depth", "0")
	req.Header.Set("Content-Type", "application/xml; charset=utf-8")
	res, err := httpc.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusMultiStatus {
		return nil, fmt.Errorf("PROPFIND %s %s: %s", u.Redacted(), name, res.Status)
	}

	var ms struct {
		Responses []struct {
			Propstats []struct {
				Prop struct {
					Values []struct {
						XMLName xml.Name
						Href    string `xml:"DAV: href"`
					} `xml:",any"`
				} `xml:"DAV: prop"`
			} `xml:"DAV: propstat"`
		} `xml:"DAV: response"`
	}
	if err := xml.NewDecoder(res.Body).Decode(&ms); err != nil {
		return nil, fmt.Errorf("PROPFIND %s %s: %w", u.Redacted(), name, err)
	}
	for _, r := range ms.Responses {
		for _, ps := range r.Propstats {
			for _, v := range ps.Prop.Values {
				if v.XMLName.Space == space && v.XMLName.Local == name && v.Href != "" {
					// Relative to where the request ended up after redirects
					return res.Request.URL.Parse(strings.TrimSpace(v.Href))
				}
			}
		}
	}
	return nil, fmt.Errorf("PROPFIND %s: no %s", u.Redacted(), name)
}

// dateTime reads a DATE or DATE-TIME property. Floating times and unknown
// TZIDs fall back to loc.
func dateTime(props ical.Props, name string, loc *time.Location) (t time.Time, isDate bool, err error) {
	prop := props.Get(name)
	if prop == nil {
		return time.Time{}, false, errors.New("missing " + name)
	}
	isDate = prop.ValueType() == ical.ValueDate || len(prop.Value) == len("20060102")
	t, err = prop.DateTime(loc)
	if err != nil && prop.Params.Get(ical.PropTimezoneID) != "" {
		t, err = time.ParseInLocation("20060102T150405", prop.Value, loc)
	}
	return t, isDate, err
}
