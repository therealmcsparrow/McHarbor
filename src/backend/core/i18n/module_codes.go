// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package i18n

import (
	"errors"
	"fmt"
	"slices"
	"sync"
)

// Messages is one owner's translations, language first, then code.
type Messages map[Lang]map[MsgCode]string

// ErrNoModuleName is returned when messages are registered without a module name, which would
// leave a duplicate code with no owner to name.
var ErrNoModuleName = errors.New("i18n: module messages registered without a module name")

// DuplicateCodeError refuses a module code that core or another module already translates, so
// one code can never carry two different messages.
type DuplicateCodeError struct {
	Code   MsgCode
	Module string
	Owner  string
}

// Error names the code, the module that tried to register it and the owner that holds it.
func (e *DuplicateCodeError) Error() string {
	return fmt.Sprintf("i18n: module %s registers code %s, already owned by %s", e.Module, e.Code, e.Owner)
}

// MissingTranslationError refuses a module code that lacks one of the six languages, because
// T() would silently answer in English there.
type MissingTranslationError struct {
	Code   MsgCode
	Module string
	Lang   Lang
}

// Error names the code, the module and the language it is missing in.
func (e *MissingTranslationError) Error() string {
	return fmt.Sprintf("i18n: module %s code %s has no %s translation", e.Module, e.Code, e.Lang)
}

// ModuleMessageRegistry records which module owns which code and folds the messages into the
// maps T() reads. Registration happens at init time only; T() reads without a lock, as it
// always has for the codes_*.go files.
type ModuleMessageRegistry struct {
	mu     sync.Mutex
	target map[Lang]map[MsgCode]string
	owner  map[MsgCode]string
}

// NewModuleMessageRegistry returns a registry that folds into target; a test passes its own
// maps so it never touches the host's translations.
func NewModuleMessageRegistry(target map[Lang]map[MsgCode]string) *ModuleMessageRegistry {
	return &ModuleMessageRegistry{target: target, owner: map[MsgCode]string{}}
}

// ModuleMessages is the host's registry, folding into the maps T() reads; a module registers
// into it from init() today and through module.Contribute once the module host boots modules.
var ModuleMessages = NewModuleMessageRegistry(translations)

// RegisterModule adds every set of messages, or none: a code without all six languages, a
// code core or another module already translates, or a code repeated in this call is refused.
func (r *ModuleMessageRegistry) RegisterModule(module string, sets ...Messages) error {
	if module == "" {
		return ErrNoModuleName
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	merged := Messages{}
	for _, set := range sets {
		for lang, msgs := range set {
			if merged[lang] == nil {
				merged[lang] = map[MsgCode]string{}
			}
			for code, text := range msgs {
				if _, dup := merged[lang][code]; dup {
					return &DuplicateCodeError{Code: code, Module: module, Owner: module}
				}
				merged[lang][code] = text
			}
		}
	}
	codes := make([]MsgCode, 0, len(merged[EN]))
	seen := map[MsgCode]bool{}
	for _, msgs := range merged {
		for code := range msgs {
			if !seen[code] {
				seen[code] = true
				codes = append(codes, code)
			}
		}
	}
	slices.Sort(codes)
	for _, code := range codes {
		if owner := r.owner[code]; owner != "" {
			return &DuplicateCodeError{Code: code, Module: module, Owner: owner}
		}
		if _, core := r.target[EN][code]; core {
			return &DuplicateCodeError{Code: code, Module: module, Owner: "core"}
		}
		for _, lang := range supported {
			if _, ok := merged[lang][code]; !ok {
				return &MissingTranslationError{Code: code, Module: module, Lang: lang}
			}
		}
	}
	for _, code := range codes {
		r.owner[code] = module
		for _, lang := range supported {
			if r.target[lang] == nil {
				r.target[lang] = map[MsgCode]string{}
			}
			r.target[lang][code] = merged[lang][code]
		}
	}
	return nil
}

// Owner returns the module that registered code, or "" when core or nobody owns it.
func (r *ModuleMessageRegistry) Owner(code MsgCode) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.owner[code]
}

// Codes returns every module-registered code, sorted, so a test or a dump is deterministic.
func (r *ModuleMessageRegistry) Codes() []MsgCode {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]MsgCode, 0, len(r.owner))
	for c := range r.owner {
		out = append(out, c)
	}
	slices.Sort(out)
	return out
}
