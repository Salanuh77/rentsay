package portals_test

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"github.com/cucumber/godog"
)

type portal struct{ State, Name, Area, URL string }

func TestRentalPortals(t *testing.T) {
	data, err := os.ReadFile("../../lib/rental-portals.json")
	if err != nil {
		t.Fatal(err)
	}
	var entries []portal
	if err := json.Unmarshal(data, &entries); err != nil {
		t.Fatal(err)
	}
	suite := godog.TestSuite{
		Name:    "rental-openings",
		Options: &godog.Options{Format: "progress", Paths: []string{"coverage.feature"}, TestingT: t, Strict: true},
		ScenarioInitializer: func(sc *godog.ScenarioContext) {
			var state string
			var selected portal
			sc.Step(`^I am looking for rental openings in "([^"]+)"$`, func(s string) { state = s })
			sc.Step(`^I look up "([^"]+)"$`, func(name string) error {
				for _, entry := range entries {
					if entry.State == state && entry.Name == name {
						selected = entry
						return nil
					}
				}
				return fmt.Errorf("no %q in %s", name, state)
			})
			sc.Step(`^the program covers "([^"]+)"$`, func(area string) error {
				if selected.Area != area {
					return fmt.Errorf("area %q, expected %q", selected.Area, area)
				}
				return nil
			})
			sc.Step(`^the program links to "([^"]+)"$`, func(url string) error {
				if selected.URL != url {
					return fmt.Errorf("link %q, expected %q", selected.URL, url)
				}
				return nil
			})
		},
	}
	if suite.Run() != 0 {
		t.Fail()
	}
}
