// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package importer

import (
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

// portainerStack is the part of Portainer's Stack record the import reads. The API and the
// database store the same JSON: tagged fields under their tags, GitConfig under Go names.
type portainerStack struct {
	ID               int               `json:"Id"`
	Name             string            `json:"Name"`
	Type             int               `json:"Type"`
	EndpointID       int               `json:"EndpointId"`
	EntryPoint       string            `json:"EntryPoint"`
	Env              []portainerEnvVar `json:"Env"`
	Namespace        string            `json:"Namespace"`
	AdditionalFiles  []string          `json:"AdditionalFiles"`
	GitConfig        *portainerGit     `json:"GitConfig"`
	ProjectPath      string            `json:"ProjectPath"`
	StackFileVersion int               `json:"StackFileVersion"`
	WorkflowID       int               `json:"WorkflowID"`
}

// portainerEnvVar is one stack variable as Portainer keeps it.
type portainerEnvVar struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// portainerGit is a stack's repository and, when the source held it, its login.
type portainerGit struct {
	URL            string
	ReferenceName  string
	ConfigFilePath string
	ConfigHash     string
	Authentication *portainerGitAuth
}

// portainerGitAuth is a Git login as Portainer stores it: the password sits in the database as a
// plain JSON string (only API answers blank it), and GitCredentialID names a saved credential
// whose record this reader does not know, so such a login arrives without its password.
type portainerGitAuth struct {
	Username        string
	Password        string
	GitCredentialID int
}

// portainerRegistry is the part of a Portainer registry the import reads; the API never fills
// Password, the database does when it is not encrypted.
type portainerRegistry struct {
	ID             int    `json:"Id"`
	Name           string `json:"Name"`
	URL            string `json:"URL"`
	Username       string `json:"Username"`
	Password       string `json:"Password"`
	Authentication bool   `json:"Authentication"`
}

// portainerEndpoint is an environment by id, name and type.
type portainerEndpoint struct {
	ID   int    `json:"Id"`
	Name string `json:"Name"`
	Type int    `json:"Type"`
}

// Portainer stack and endpoint types the import tells apart.
const (
	portainerSwarmStack      = 1
	portainerComposeStack    = 2
	portainerKubernetesStack = 3
)

// kubernetesEndpointTypes are Portainer's Kubernetes environment types (local, agent, edge agent).
var kubernetesEndpointTypes = map[int]bool{5: true, 6: true, 7: true}

// stackTypeOf tells a Compose stack from a Swarm or a Kubernetes one. StackType counts Swarm 1,
// Compose 2, Kubernetes 3 (api/portainer.go, release 2.45.6); a namespace or a Kubernetes endpoint
// type also marks a Kubernetes stack, and any other value is treated as one rather than as Compose.
func stackTypeOf(s portainerStack, endpointType int) string {
	switch {
	case s.Namespace != "" || kubernetesEndpointTypes[endpointType]:
		return StackKubernetes
	case s.Type == portainerSwarmStack:
		return StackSwarm
	case s.Type == portainerComposeStack:
		return StackCompose
	case s.Type == portainerKubernetesStack:
		return StackKubernetes
	}
	return StackKubernetes
}

// envText renders Portainer's variable list as .env text.
func envText(vars []portainerEnvVar) string {
	var b strings.Builder
	for _, v := range vars {
		if v.Name == "" || strings.ContainsAny(v.Name, "=\n\r") {
			continue
		}
		val := strings.ReplaceAll(strings.ReplaceAll(v.Value, "\r", ""), "\n", "\\n")
		fmt.Fprintf(&b, "%s=%s\n", v.Name, val)
	}
	return b.String()
}

// stripUserinfo removes any credential embedded in a repository URL.
func stripUserinfo(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.User == nil {
		return raw
	}
	u.User = nil
	return u.String()
}

// stagePortainer turns Portainer's records into items: every stack is listed, Swarm and
// Kubernetes stacks with the reason they are skipped, and every registry.
func stagePortainer(stacks []portainerStack, files map[int]string, fileErr map[int]string, registries []portainerRegistry, endpoints []portainerEndpoint, passwordsKnown bool) []StagedItem {
	epType := map[int]int{}
	for _, e := range endpoints {
		epType[e.ID] = e.Type
	}
	sort.Slice(stacks, func(i, j int) bool { return stacks[i].ID < stacks[j].ID })
	var items []StagedItem
	for _, s := range stacks {
		it := StagedItem{
			Kind: KindStack, SourceRef: strconv.Itoa(s.ID), Name: composeProjectName(s.Name),
			StackType: stackTypeOf(s, epType[s.EndpointID]), PortainerEndpoint: strconv.Itoa(s.EndpointID),
			Compose: files[s.ID], Env: envText(s.Env),
		}
		if it.StackType != StackCompose {
			// No plugin capability accepts an imported stack yet, so the type is listed and skipped.
			it.SkipReason = skipStackType
		}
		if it.SkipReason == "" && it.Compose == "" {
			code := fileErr[s.ID]
			if code == "" {
				code = "file_missing"
			}
			it.Notes = append(it.Notes, Finding{Code: code, Severity: SeverityBlocking})
		}
		if len(s.AdditionalFiles) > 0 {
			it.Notes = append(it.Notes, Finding{Code: "additional_files", Severity: SeverityWarning, Detail: strings.Join(s.AdditionalFiles, ", ")})
		}
		if s.GitConfig != nil && s.GitConfig.URL != "" {
			it.Git = &GitSource{URL: stripUserinfo(s.GitConfig.URL), Branch: s.GitConfig.ReferenceName, Path: s.GitConfig.ConfigFilePath,
				Commit: s.GitConfig.ConfigHash, HasCredentials: s.GitConfig.Authentication != nil}
			if a := s.GitConfig.Authentication; a != nil {
				it.Git.Username = a.Username
				it.GitPassword = a.Password
			}
			if it.Git.HasCredentials {
				it.Notes = append(it.Notes, Finding{Code: "git_credentials", Severity: SeverityInfo})
			}
		}
		items = append(items, it)
	}
	sort.Slice(registries, func(i, j int) bool { return registries[i].ID < registries[j].ID })
	for _, r := range registries {
		data := &RegistryData{URL: r.URL, Username: r.Username}
		needsAuth := r.Authentication || r.Username != ""
		if needsAuth {
			if passwordsKnown && r.Password != "" {
				data.Password = r.Password
			} else {
				data.NeedsPassword = true
			}
		}
		items = append(items, StagedItem{Kind: KindRegistry, SourceRef: strconv.Itoa(r.ID), Name: r.Name, Registry: data})
	}
	return items
}

// endpointNames maps endpoint ids to names for the review's endpoint map.
func endpointNames(endpoints []portainerEndpoint) map[string]string {
	out := map[string]string{}
	for _, e := range endpoints {
		out[strconv.Itoa(e.ID)] = e.Name
	}
	return out
}
