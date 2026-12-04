// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package appstore

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrAppStoreNotFound     i18n.MsgCode = "err.appstore.not_found"
	ErrAppStoreSlugRequired i18n.MsgCode = "err.appstore.slug_required"
)

// appstoreMessages holds the six translations of every code above.
var appstoreMessages = i18n.Messages{
	i18n.EN: {
		ErrAppStoreNotFound:     "App not found",
		ErrAppStoreSlugRequired: "App slug is required",
	},
	i18n.NL: {
		ErrAppStoreNotFound:     "App niet gevonden",
		ErrAppStoreSlugRequired: "App-slug is vereist",
	},
	i18n.DE: {
		ErrAppStoreNotFound:     "App nicht gefunden",
		ErrAppStoreSlugRequired: "App-Slug ist erforderlich",
	},
	i18n.ES: {
		ErrAppStoreNotFound:     "Aplicación no encontrada",
		ErrAppStoreSlugRequired: "Se requiere aplicación slug",
	},
	i18n.FR: {
		ErrAppStoreNotFound:     "Application introuvable",
		ErrAppStoreSlugRequired: "Le slug de l'application est requis",
	},
	i18n.PT: {
		ErrAppStoreNotFound:     "Aplicativo não encontrado",
		ErrAppStoreSlugRequired: "O slug do aplicativo é obrigatório",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("appstore", appstoreMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
