package main

import (
	"os"
	"reflect"
	"sort"
	"strings"
)

// Every call of the Blood program sets all options that the SDK has. So a Go field that is always empty is one that Blood does not offer.
// Some generated calls do not set all of them, so their entries can also mean "not tested".
type gaps map[string]bool

const gapsFile = "tests/compat/gaps.txt"

// checkGaps compares with the known list. With `write` it makes the list new.
func checkGaps(write bool) []string {
	var now []string
	for _, key := range options.missing() {
		now = append(now, "option "+key)
	}
	for _, key := range fields.missing() {
		now = append(now, "field "+key)
	}
	if write {
		check(os.WriteFile(gapsFile, []byte(strings.Join(now, "\n")+"\n"), 0o644))
		return nil
	}
	old, err := os.ReadFile(gapsFile)
	check(err)
	known := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(string(old)), "\n") {
		known[line] = true
	}
	var bad []string
	for _, line := range now {
		if !known[line] {
			bad = append(bad, "new gap: "+line)
		}
		delete(known, line)
	}
	for line := range known {
		bad = append(bad, "no gap any more, remove it from "+gapsFile+": "+line)
	}
	return bad
}

func (g gaps) see(key string, used bool) { g[key] = g[key] || used }

func (g gaps) missing() []string {
	var out []string
	for key, used := range g {
		if !used {
			out = append(out, key)
		}
	}
	sort.Strings(out)
	return out
}

func wireName(f reflect.StructField) string {
	if name, _, _ := strings.Cut(f.Tag.Get("json"), ","); name != "" && name != "-" {
		return name
	}
	for _, kind := range []string{"queryParam", "header", "multipartForm", "pathParam"} {
		if _, name, ok := strings.Cut(f.Tag.Get(kind), "name="); ok {
			name, _, _ = strings.Cut(name, ",")
			return name
		}
	}
	return f.Name
}

// sent walks the arguments that Go read from a request of Blood.
func (g gaps) sent(v reflect.Value) {
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if !v.IsNil() {
			g.sent(v.Elem())
		}
	case reflect.Slice:
		for i := 0; i < v.Len(); i++ {
			g.sent(v.Index(i))
		}
	case reflect.Map:
		for _, k := range v.MapKeys() {
			g.sent(v.MapIndex(k))
		}
	case reflect.Struct:
		t := v.Type()
		if !strings.Contains(t.PkgPath(), "go-sdk/models") {
			return
		}
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			if !f.IsExported() || f.Tag.Get("union") == "unknown" {
				continue
			}
			used := !v.Field(i).IsZero()
			g.see(t.Name()+"."+wireName(f), used)
			if used {
				g.sent(v.Field(i))
			}
		}
	}
}

// read walks a reply next to what Blood made of it.
func (g gaps) read(at string, blood, sent any) {
	switch y := sent.(type) {
	case map[string]any:
		x, ok := blood.(map[string]any)
		if !ok {
			return
		}
		for k := range y {
			_, found := x[k]
			if inner, ok := y[k].(map[string]any); ok && !found && k == "data" {
				g.read(at, blood, inner) // Blood returns what is inside.
				continue
			}
			g.see(at+"."+k, found)
			g.read(at+"."+k, x[k], y[k])
		}
	case []any:
		if x, ok := blood.([]any); ok && len(x) == len(y) {
			for i := range y {
				g.read(at+"[]", x[i], y[i])
			}
		}
	}
}
