// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

// govSecretPolicy is the policy summary the vault's list carries for a secret whose policy is not
// the default: the reveal mode, approvals a reveal needs, and how many principals narrow reveal and use.
type govSecretPolicy struct {
	RevealMode       string `json:"revealMode"`
	RevealApprovers  int    `json:"revealApprovers"`
	OnExpiry         string `json:"onExpiry"`
	RevealPrincipals int    `json:"revealPrincipals"`
	UsePrincipals    int    `json:"usePrincipals"`
	Pending          bool   `json:"pending"`
}

// protectedSecrets lists the secrets with a policy of their own, in the report's name order.
func protectedSecrets(f secretFacts) []secretState {
	var out []secretState
	for _, s := range f.States {
		if s.Row.Policy != nil {
			out = append(out, s)
		}
	}
	return out
}

func revealModeLabel(mode string) (string, Status) {
	switch mode {
	case "never":
		return "Never", StatusGood
	case "two_person":
		return "Two people", StatusGood
	}
	return "Default", StatusMuted
}

// principalsLabel reads a principal count: none means the policy does not narrow that action.
func principalsLabel(n int) string {
	if n == 0 {
		return "Anyone RBAC allows"
	}
	return plural(n, "listed principal", "listed principals")
}

// protectedSecretsTable is the "Protected secrets" table: each secret with a policy of its own,
// its reveal mode, the approvals a reveal needs, and who it narrows reveal and use to.
func protectedSecretsTable(list []secretState) Block {
	rows := make([][]Cell, 0, len(list))
	for _, s := range list {
		p := s.Row.Policy
		mode, tone := revealModeLabel(p.RevealMode)
		approvers := "—"
		if p.RevealMode == "two_person" {
			approvers = fmtInt(p.RevealApprovers)
		}
		expiry := "Warn"
		if p.OnExpiry == "block" {
			expiry = "Block"
		}
		pending := "No"
		if p.Pending {
			pending = "Awaiting approval"
		}
		rows = append(rows, []Cell{
			cell(s.Row.Name),
			cell(titleCase(orDash(s.Row.Scope))),
			pill(mode, tone),
			cell(approvers),
			cell(principalsLabel(p.RevealPrincipals)),
			cell(principalsLabel(p.UsePrincipals)),
			cell(expiry),
			cell(pending),
		})
	}
	return table([]Column{
		{Label: "Secret", Width: 2.2},
		{Label: "Scope", Width: 1.1},
		{Label: "Reveal", Width: 1.1},
		{Label: "Approvers", Width: 0.9, Align: "right"},
		{Label: "Who may reveal", Width: 1.5},
		{Label: "Who may link", Width: 1.5},
		{Label: "On expiry", Width: 0.9},
		{Label: "Loosening held", Width: 1.2},
	}, rows, "Protected secrets", "A policy only narrows what roles already allow; loosening a protected one needs a second person.")
}

// protectedSecretsBlocks is the tactical section's protected-secrets part, or nothing when no
// secret carries a policy of its own.
func protectedSecretsBlocks(f secretFacts) []Block {
	list := protectedSecrets(f)
	if len(list) == 0 {
		return nil
	}
	return []Block{heading(2, "Protected secrets"), protectedSecretsTable(list)}
}
