package config

import (
	"reflect"
	"strings"
	"testing"
)

func TestRuntimeSources(t *testing.T) {
	for _, tc := range []struct{ name, body, tool, spec string }{
		{"package.json", `{"engines":{"node":">=18","npm":"10"},"packageManager":"pnpm@9.1.0+sha512.abc"}`, "node", ">=18"},
		{"pyproject.toml", "[project]\nrequires-python = '>=3.9' # ok", "python", ">=3.9"},
		{"pyproject.toml", "[tool.poetry.dependencies]\npython = \"^3.10\"", "python", "^3.10"},
		{"poetry.lock", "[[package]]\npython-versions = '*'\n[metadata]\npython-versions = '>=3.8'", "python", ">=3.8"},
		{"uv.lock", "requires-python = '>=3.12'", "python", ">=3.12"},
		{".python-version", "3.11\n", "python", "3.11"}, {".node-version", "v20", "node", "v20"}, {".nvmrc", "22", "node", "22"},
	} {
		var c Config
		c.Add(tc.name, []byte(tc.body))
		if len(c.Issues) > 0 || len(c.Declarations) == 0 || c.Declarations[0].Tool != tc.tool || c.Declarations[0].Spec != tc.spec {
			t.Errorf("%s %+v", tc.name, c)
		}
		if tc.name == "package.json" && (c.Manager != "pnpm" || len(c.Declarations) != 3 || c.Declarations[2].Spec != "9.1.0") {
			t.Fatal(c)
		}
	}
}
func TestMalformed(t *testing.T) {
	for _, input := range [][2]string{{"package.json", "{"}, {"package.json", "null"}, {"package.json", `{"engines":3}`}, {"package.json", `{"engines":{"node":true}}`}, {"package.json", `{"packageManager":"rogue@1"}`}, {"package.json", `{"engines":{},"engines":{}}`}, {"pyproject.toml", "[broken"}, {"pyproject.toml", "[project]\nrequires-python = 3.4"}, {"uv.lock", "bad"}, {".python-version", "3.11\n3.12"}, {".env", "!not-a-key"}, {".env", "X='unterminated"}, {".env.required", "123=bad"}, {"pyvenv.cfg", "not-a-setting"}} {
		var c Config
		c.Add(input[0], []byte(input[1]))
		if len(c.Issues) == 0 {
			t.Errorf("accepted %v", input)
		}
	}
}
func TestRequiredOnce(t *testing.T) {
	files := map[string]string{
		".env.example":  "SHARED= # required\nEXAMPLE_ONLY= # required\n",
		".env.required": "# names\nREQUIRED_ONLY\nSHARED\n",
	}
	for _, order := range [][]string{{".env.example", ".env.required"}, {".env.required", ".env.example"}} {
		var c Config
		for _, name := range order {
			c.Add(name, []byte(files[name]))
		}
		got := map[string]string{}
		for _, r := range c.Required {
			got[r.Key] = r.Source
		}
		if len(c.Required) != 3 || len(c.Issues) > 0 || got["SHARED"] != ".env.required line 3" ||
			got["EXAMPLE_ONLY"] != ".env.example line 2" || got["REQUIRED_ONLY"] != ".env.required line 2" {
			t.Errorf("%v: %+v", order, c)
		}
	}
	// A malformed file contributes nothing, so the other file stays the source.
	var c Config
	c.Add(".env.example", []byte(files[".env.example"]))
	c.Add(".env.required", []byte("SHARED\nnot valid\n"))
	if len(c.Required) != 2 || c.Required[0] != (Requirement{"SHARED", ".env.example line 1"}) || len(c.Issues) != 1 {
		t.Error(c)
	}
}

func TestEnvironment(t *testing.T) {
	var c Config
	c.Add(".env.example", []byte("OPTIONAL=x\nTOKEN= # required\n"))
	c.Add(".env.required", []byte("# public keys\nA\nB=\n"))
	c.Add(".env", []byte("export TOKEN='secret'\nA=\"\"\nB= # empty\n"))
	if len(c.Required) != 3 || len(c.Issues) > 0 || c.Env["TOKEN"] != Present || c.Env["A"] != Empty || c.Env["B"] != Empty || c.Env["NA"] != Missing {
		t.Fatal(c)
	}
	c.Add(".env", []byte("X="+strings.Repeat("x", 10000)+"\n"))
	if c.Env["X"] != Present {
		t.Fatal("long value")
	}
}
func TestMarkers(t *testing.T) {
	var c Config
	for _, f := range []string{"package-lock.json", "pnpm-lock.yaml", "yarn.lock", "bun.lock", "requirements.txt", "tsconfig.json"} {
		c.Add(f, nil)
	}
	c.Add(".venv/pyvenv.cfg", []byte("home = /example\nversion = 3.11.4\n"))
	if len(c.Locks) != 4 || len(c.Venvs) != 1 || !c.Venvs[0].Valid || len(c.Issues) > 0 {
		t.Fatal(c)
	}
}

func TestConfigEncodings(t *testing.T) {
	for _, file := range []struct{ name, lf string }{
		{"package.json", "{\n  \"engines\": {\"node\": \">=18\"}\n}\n"},
		{"pyproject.toml", "[project]\nrequires-python = '>=3.10'\n"},
		{".env.required", "TRIAGE_TEST_KEY\n"},
	} {
		t.Run(file.name, func(t *testing.T) {
			var baseline Config
			baseline.Add(file.name, []byte(file.lf))
			if len(baseline.Issues) != 0 || len(baseline.Declarations)+len(baseline.Required) != 1 {
				t.Fatalf("unexpected LF baseline: %+v", baseline)
			}
			crlf := strings.ReplaceAll(file.lf, "\n", "\r\n")
			const bom = "\xef\xbb\xbf"
			for _, tc := range []struct{ name, body string }{
				{"LF", file.lf}, {"CRLF", crlf}, {"BOM-LF", bom + file.lf}, {"BOM-CRLF", bom + crlf},
			} {
				var got Config
				got.Add(file.name, []byte(tc.body))
				if !reflect.DeepEqual(got, baseline) {
					t.Errorf("%s: got %+v, want %+v", tc.name, got, baseline)
				}
			}
			var bad Config
			bad.Add(file.name, []byte(bom+file.lf+"\xff"))
			if !reflect.DeepEqual(bad.Issues, []string{file.name}) || len(bad.Declarations)+len(bad.Required) != 0 {
				t.Errorf("invalid UTF-8 supplied evidence or lost the parse issue: %+v", bad)
			}
		})
	}
}
