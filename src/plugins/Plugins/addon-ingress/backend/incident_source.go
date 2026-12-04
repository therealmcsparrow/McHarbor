// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incidentsource"
)

var _ incidentsource.Provider = (*IngressPlugin)(nil)

const (
	subjectCert        = "ingress_certificate"
	signalCertExpiring = "certificate_expiring"
	certWarnDays       = 14
	incidentScanLimit  = 30 * time.Second
)

// IncidentSubjectTypes declares the one thing this plugin watches: a certificate.
func (p *IngressPlugin) IncidentSubjectTypes() []incidentsource.SubjectType {
	return []incidentsource.SubjectType{{
		Type: subjectCert, Label: "Ingress certificate",
		Signals: []incidentsource.SignalDecl{
			{Key: signalCertExpiring, Label: "Certificate expires within 14 days", Strength: 4},
		},
	}}
}

// IncidentSignals raises one signal per route hostname whose certificate is within the warning window.
func (p *IngressPlugin) IncidentSignals(ctx context.Context, _ time.Time) ([]incidentsource.Signal, error) {
	if p.svc == nil {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, incidentScanLimit)
	defer cancel()
	envs, err := p.svc.st.controllerEnvs(ctx)
	if err != nil {
		return nil, fmt.Errorf("ingress incidents: %w", err)
	}
	var out []incidentsource.Signal
	for _, env := range envs {
		certs, err := p.svc.Certs(ctx, env)
		if err != nil {
			continue
		}
		for _, c := range certs {
			if c.DaysLeft > certWarnDays {
				continue
			}
			out = append(out, incidentsource.Signal{
				EnvironmentID: env, SubjectType: subjectCert, SubjectID: c.Host, SubjectName: c.Host,
				Group: "ingress", Signal: signalCertExpiring, Count: 1, At: time.Now(),
				Detail: "certificate expires " + c.NotAfter + " (" + strconv.Itoa(c.DaysLeft) + " days)",
			})
		}
	}
	return out, nil
}

// IncidentEvidence returns the certificate's facts for the incident record.
func (p *IngressPlugin) IncidentEvidence(ctx context.Context, _, environmentID, subjectID string, _, _ time.Time) (*incidentsource.Evidence, error) {
	facts := map[string]string{"hostname": subjectID}
	if p.svc != nil {
		if certs, err := p.svc.Certs(ctx, environmentID); err == nil {
			for _, c := range certs {
				if c.Host == subjectID {
					facts["notAfter"], facts["issuer"], facts["daysLeft"] = c.NotAfter, c.Issuer, strconv.Itoa(c.DaysLeft)
				}
			}
		}
	}
	return &incidentsource.Evidence{Facts: facts}, nil
}

// IncidentSettled reports true once the certificate was renewed beyond the window or its route is gone.
func (p *IngressPlugin) IncidentSettled(ctx context.Context, _, environmentID, subjectID string) (bool, error) {
	if p.svc == nil {
		return false, nil
	}
	certs, err := p.svc.Certs(ctx, environmentID)
	if err != nil {
		return false, err
	}
	for _, c := range certs {
		if c.Host == subjectID {
			return c.DaysLeft > certWarnDays, nil
		}
	}
	return true, nil
}
