package rules

import (
	"github.com/CristianFPS101/RuntimeTriage/internal/config"
	"github.com/CristianFPS101/RuntimeTriage/internal/probe"
	"strings"
	"testing"
)

func TestParallelBunLockfiles(t *testing.T) {
	var c config.Config
	c.Add("bun.lock", nil)
	expect(t, Managers(c, probe.Snapshot{}), "JS004", Pass)
	c.Add("bun.lockb", nil)
	expect(t, Managers(c, probe.Snapshot{}), "JS004", Warning)
}

func TestShrinkwrapOwnership(t *testing.T) {
	for _, test := range []struct {
		files   string
		manager string
		want    State
	}{
		{"npm-shrinkwrap.json", "", Pass},
		{"npm-shrinkwrap.json", "npm", Pass},
		{"npm-shrinkwrap.json", "yarn", Warning},
		{"npm-shrinkwrap.json, package-lock.json", "", Pass},
		{"npm-shrinkwrap.json, package-lock.json", "npm", Pass},
		{"npm-shrinkwrap.json, package-lock.json", "pnpm", Warning},
		{"npm-shrinkwrap.json, pnpm-lock.yaml", "", Warning},
		{"npm-shrinkwrap.json, yarn.lock", "", Warning},
		{"npm-shrinkwrap.json, yarn.lock", "npm", Warning},
		{"npm-shrinkwrap.json, package-lock.json, yarn.lock", "", Warning},
		{"package-lock.json, yarn.lock", "", Warning},
	} {
		c := config.Config{Manager: test.manager}
		for name := range strings.SplitSeq(test.files, ", ") {
			c.Add(name, nil)
		}
		evidence := test.files
		if test.manager != "" {
			evidence += ", declared " + test.manager
		}
		if got := Managers(c, probe.Snapshot{})[0]; got.ID != "JS004" || got.State != test.want || got.Evidence != evidence {
			t.Errorf("%s declared %q: %+v", test.files, test.manager, got)
		}
	}
}
