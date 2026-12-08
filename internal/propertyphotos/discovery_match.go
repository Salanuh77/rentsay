package propertyphotos

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

var words = regexp.MustCompile(`[a-z0-9]+`)
var houseNumber = regexp.MustCompile(`^[0-9]{1,6}$`)
var numberRange = regexp.MustCompile(`(?i)\b\d{1,5}\s*(?:[-–—&]|and|to)\s*\d{1,5}\b`)
var forms = map[string]string{"street": "st", "avenue": "ave", "drive": "dr", "boulevard": "blvd", "lane": "ln", "place": "pl", "road": "rd", "court": "ct", "terrace": "ter", "parkway": "pkwy", "circle": "cir", "highway": "hwy", "north": "n", "south": "s", "east": "e", "west": "w", "northwest": "nw", "northeast": "ne", "southwest": "sw", "southeast": "se", "first": "1st", "second": "2nd", "third": "3rd", "fourth": "4th", "fifth": "5th", "sixth": "6th", "seventh": "7th", "eighth": "8th", "ninth": "9th", "tenth": "10th"}

func addressWords(s string) []string {
	out := words.FindAllString(strings.ToLower(s), -1)
	for i, v := range out {
		if t, ok := forms[v]; ok {
			out[i] = t
		}
	}
	return out
}

type rentalEvidence struct{ propertyKey, address, city, state, zip, evidence string }
type addressIndex map[string][]rentalEvidence

var directions = []string{"n", "s", "e", "w", "ne", "nw", "se", "sw"}
var ordinalStreet = regexp.MustCompile(`^[1-9][0-9]*(?:st|nd|rd|th)$`)

func (idx addressIndex) add(r rentalEvidence) {
	tokens := addressWords(r.address)
	if len(tokens) < 3 || len(tokens) > 9 || !houseNumber.MatchString(tokens[0]) || strings.ContainsAny(r.address, "#/-") {
		return
	}
	for _, part := range tokens {
		if slices.Contains([]string{"apt", "apartment", "unit", "suite", "ste"}, part) {
			return
		}
	}
	keys := []string{strings.Join(tokens, " ")}
	grid := r.state == "MN" && strings.EqualFold(r.city, "Minneapolis") && len(tokens) >= 4
	if last := tokens[len(tokens)-1]; grid && ordinalStreet.MatchString(tokens[1]) && slices.Contains(directions, last) {
		alt := []string{tokens[0], last}
		alt = append(alt, tokens[1:len(tokens)-1]...)
		keys = append(keys, strings.Join(alt, " "))
	}
	if grid && ordinalStreet.MatchString(tokens[2]) && slices.Contains(directions, tokens[1]) {
		alt := append([]string{tokens[0]}, tokens[2:]...)
		alt = append(alt, tokens[1])
		keys = append(keys, strings.Join(alt, " "))
	}
	for _, k := range keys {
		exists := slices.ContainsFunc(idx[k], func(previous rentalEvidence) bool { return previous.propertyKey == r.propertyKey })
		if !exists {
			idx[k] = append(idx[k], r)
		}
	}
}
func (idx addressIndex) matches(text string) []rentalEvidence {
	tokens := addressWords(text)
	found := map[string]rentalEvidence{}
	for i, token := range tokens {
		if !houseNumber.MatchString(token) {
			continue
		}
		for end := min(len(tokens), i+9); end >= i+3; end-- {
			hits := idx[strings.Join(tokens[i:end], " ")]
			if len(hits) == 0 {
				continue
			}
			if end < len(tokens) && slices.Contains(directions, tokens[end]) {
				break
			}
			for _, r := range hits {
				found[r.propertyKey] = r
			}
			break
		}
	}
	out := make([]rentalEvidence, 0, len(found))
	for _, r := range found {
		out = append(out, r)
	}
	return out
}
func arcgisEvidence(layer, where, fields string) string {
	q := url.Values{"where": {where}, "outFields": {fields}, "returnGeometry": {"false"}, "f": {"pjson"}}
	return strings.TrimSuffix(layer, "/") + "/query?" + q.Encode()
}
func literal(v string) string { return "'" + strings.ReplaceAll(v, "'", "''") + "'" }
func addressProof(layer, feed, address, city, state, external string) string {
	if feed == "minneapolis-licenses" {
		return arcgisEvidence(layer, "licenseNumber="+literal(external), "address,licenseNumber,status")
	}
	return arcgisEvidence(layer, fmt.Sprintf("UPPER(STD_ADDR)=%s AND UPPER(STD_CITY)=%s AND STD_ST=%s", literal(strings.ToUpper(address)), literal(strings.ToUpper(city)), literal(state)), "STD_ADDR,STD_CITY,STD_ST,STD_ZIP5")
}
