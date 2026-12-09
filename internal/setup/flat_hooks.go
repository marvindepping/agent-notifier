package setup

import (
	"encoding/json"
	"fmt"
)

// Copilot CLI and the Grok Agents Window both use version 1 flat command arrays.
// Each harness supplies its own command format and ownership check.
type flatHooks struct {
	specs  []Hook
	owns   func(item *Object, h Hook) bool
	update func(item *Object, bin string, h Hook)
}

func (f flatHooks) count(file string) int {
	doc, err := load(file)
	if err != nil {
		return 0
	}
	table, ok := doc.Vals["hooks"].(*Object)
	if !ok {
		return 0
	}
	n := 0
	for _, spec := range f.specs {
		list, _ := table.Vals[spec.Event].([]any)
		for _, v := range list {
			if item, ok := v.(*Object); ok && f.owns(item, spec) {
				n++
			}
		}
	}
	return n
}

// edit installs or updates our entries in place. An empty bin removes them.
func (f flatHooks) edit(file, bin string) (Result, error) {
	res := Result{File: file}
	doc, err := load(file)
	if err != nil {
		return res, err
	}
	if version, exists := doc.Get("version"); exists && version != json.Number("1") {
		return res, fmt.Errorf("%s: unsupported hooks version", file)
	}
	if v, exists := doc.Get("hooks"); exists {
		if _, ok := v.(*Object); !ok {
			return res, fmt.Errorf("%s: hooks is not an object", file)
		}
	}
	if bin != "" {
		doc.Set("version", json.Number("1"))
	}
	table := hooksTable(doc)
	changed := false
	for _, spec := range f.specs {
		v, exists := table.Get(spec.Event)
		list, ok := v.([]any)
		if exists && !ok {
			return res, fmt.Errorf("%s: hooks.%s is not a list", file, spec.Event)
		}
		kept := make([]any, 0, len(list)+1)
		found := false
		for _, v := range list {
			item, ok := v.(*Object)
			if !ok || !f.owns(item, spec) {
				kept = append(kept, v)
				continue
			}
			if !found && bin != "" {
				f.update(item, bin, spec)
				kept = append(kept, item)
			}
			found = true
		}
		if !found && bin == "" {
			continue
		}
		if !found {
			item := NewObject()
			f.update(item, bin, spec)
			kept = append(kept, item)
		}
		changed = true
		if len(kept) == 0 {
			table.Delete(spec.Event)
		} else {
			table.Set(spec.Event, kept)
		}
	}
	if !changed {
		return res, nil
	}
	return save(file, doc)
}

func (f flatHooks) remove(file string) (Result, error) { return f.edit(file, "") }
