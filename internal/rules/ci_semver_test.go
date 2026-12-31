package rules

import (
	"github.com/CristianFPS101/RuntimeTriage/internal/config"
	"github.com/CristianFPS101/RuntimeTriage/internal/probe"
	"testing"
)

func TestSetupPythonUsesSemver(t *testing.T) {
	for _, tc := range []struct {
		req, action string
		want        State
	}{
		{">=3.11", "3.11.x", Pass}, {"==3.11.*", ">3.11", Error}, {"<3.11", "3.11.x", Error}, {">=3.12", "3.11 - 3.13", Pass},
	} {
		var c config.Config
		c.Add("pyproject.toml", []byte("[project]\nrequires-python = '"+tc.req+"'"))
		rt := config.Runtime{Tool: "python", Versions: []string{tc.action}, Line: 2}
		f := CI("workflow #1", rt, &c)
		if len(f) != 1 || f[0].State != tc.want {
			t.Errorf("action %q vs %q expected %s got %s", tc.action, tc.req, tc.want, f[0].State)
		}
	}
}

func TestToolVersionsPin(t *testing.T) {
	for _, tc := range []struct {
		tool, pin, action string
		want              State
	}{
		{"node", "nodejs 22.1.0", "18", Error}, {"node", "nodejs 22.1.0", "22", Pass},
		{"python", "python 3.12.4", "3.11", Error}, {"python", "python 3.12.4", "3.12", Pass},
		{"node", "nodejs system", "22", Unknown},
	} {
		var c config.Config
		c.Add("package.json", []byte("{}"))
		c.Add(".tool-versions", []byte(tc.pin+"\n"))
		rt := config.Runtime{Tool: tc.tool, Versions: []string{tc.action}, Line: 2}
		f := CI("workflow #1", rt, &c)
		if len(f) != 1 || f[0].State != tc.want {
			t.Errorf("%s vs %s expected %s got %+v", tc.pin, tc.action, tc.want, f)
		}
	}
	// A conflicting project pin is JS003, not a silent pass.
	var c config.Config
	c.Add(".nvmrc", []byte("18\n"))
	c.Add(".tool-versions", []byte("nodejs 22.1.0\n"))
	for _, f := range Runtime("node", c, probe.Snapshot{}) {
		if f.ID == "JS003" && f.State != Error {
			t.Errorf("JS003 = %s, want %s (%+v)", f.State, Error, f)
		}
	}
}
