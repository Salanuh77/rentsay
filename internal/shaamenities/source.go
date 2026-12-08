// Package shaamenities imports explicit facility descriptions from Seattle Housing Authority.
package shaamenities

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"golang.org/x/net/html"
)

const Base = "https://www.seattlehousing.org/housing/sha-housing/property/"

var buildings = []string{"cedarvale-house", "jackson-park-house", "lake-city-house", "stewart-manor"}
var zipCode = regexp.MustCompile(`^[0-9]{5}$`)

type listing struct {
	address, zip, slug string
	facts              map[string][]string
}

func class(n *html.Node, c string) bool {
	for _, a := range n.Attr {
		if a.Key == "class" {
			for _, s := range strings.Fields(a.Val) {
				if s == c {
					return true
				}
			}
		}
	}
	return false
}
func content(n *html.Node) string {
	if n.Type == html.TextNode {
		return n.Data
	}
	var s strings.Builder
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		s.WriteString(content(child))
		s.WriteByte(' ')
	}
	return strings.Join(strings.Fields(s.String()), " ")
}
func parse(r io.Reader, slug string) (listing, error) {
	root, err := html.Parse(r)
	if err != nil {
		return listing{}, err
	}
	record := listing{slug: slug, facts: map[string][]string{}}
	var city, state string
	var walk func(*html.Node, bool, string)
	walk = func(n *html.Node, inAddress bool, field string) {
		inAddress = inAddress || class(n, "field--name-field-address")
		if inAddress {
			switch {
			case class(n, "address-line1"):
				record.address = content(n)
			case class(n, "postal-code"):
				record.zip = content(n)
			case class(n, "locality"):
				city = content(n)
			case class(n, "administrative-area"):
				state = content(n)
			}
		}
		for _, key := range []string{"laundry", "accessibility", "parking"} {
			if class(n, "field--name-field-"+key) {
				field = key
			}
		}
		if field != "" && class(n, "field__item") {
			value := content(n)
			if field == "accessibility" && value == "Elevator" {
				field = "elevators"
			}
			if value != "" && len(value) <= 120 {
				record.facts[field] = append(record.facts[field], value)
			}
			return
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child, inAddress, field)
		}
	}
	walk(root, false, "")
	if record.address == "" || city != "Seattle" || state != "WA" || !zipCode.MatchString(record.zip) || len(record.facts) == 0 {
		return listing{}, fmt.Errorf("missing structured property fields on %s", slug)
	}
	return record, nil
}

func fetch(ctx context.Context, client *http.Client, base, slug string) (listing, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+slug, nil)
	if err != nil {
		return listing{}, err
	}
	req.Header.Set("User-Agent", "RentSay property records (+https://rentsay.com/coverage)")
	resp, err := client.Do(req)
	if err != nil {
		return listing{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return listing{}, fmt.Errorf("Seattle listing %s returned HTTP %d", slug, resp.StatusCode)
	}
	if resp.Request.URL.Host != req.URL.Host {
		return listing{}, errors.New("Seattle listing redirected to another publisher")
	}
	// A response exceeding the cap cannot silently produce a partial snapshot.
	const limit = 2 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return listing{}, err
	}
	if len(body) > limit {
		return listing{}, errors.New("Seattle property response exceeded 2 MiB")
	}
	return parse(strings.NewReader(string(body)), slug)
}

var OfficialClient = &http.Client{Timeout: 12 * time.Second}
