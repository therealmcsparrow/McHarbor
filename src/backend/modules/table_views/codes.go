// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package table_views

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrTableViewNotFound  i18n.MsgCode = "err.table_view.not_found"
	ErrTableViewInvalid   i18n.MsgCode = "err.table_view.invalid"
	ErrTableViewLimit     i18n.MsgCode = "err.table_view.limit"
	ErrTableViewNameTaken i18n.MsgCode = "err.table_view.name_taken"
	ErrTableViewFailed    i18n.MsgCode = "err.table_view.failed"
)

// table_viewsMessages holds the six translations of every code above.
var table_viewsMessages = i18n.Messages{
	i18n.EN: {
		ErrTableViewNotFound:  "Saved view not found",
		ErrTableViewInvalid:   "The saved view is invalid",
		ErrTableViewLimit:     "You have reached the maximum of 50 saved filters for this table",
		ErrTableViewNameTaken: "A saved filter with this name already exists",
		ErrTableViewFailed:    "Could not save the table view",
	},
	i18n.NL: {
		ErrTableViewNotFound:  "Saved view not found",
		ErrTableViewInvalid:   "The saved view is invalid",
		ErrTableViewLimit:     "You have reached the maximum of 50 saved filters for this table",
		ErrTableViewNameTaken: "A saved filter with this name already exists",
		ErrTableViewFailed:    "Could not save the table view",
	},
	i18n.DE: {
		ErrTableViewNotFound:  "Saved view not found",
		ErrTableViewInvalid:   "The saved view is invalid",
		ErrTableViewLimit:     "You have reached the maximum of 50 saved filters for this table",
		ErrTableViewNameTaken: "A saved filter with this name already exists",
		ErrTableViewFailed:    "Could not save the table view",
	},
	i18n.ES: {
		ErrTableViewNotFound:  "Saved view not found",
		ErrTableViewInvalid:   "The saved view is invalid",
		ErrTableViewLimit:     "You have reached the maximum of 50 saved filters for this table",
		ErrTableViewNameTaken: "A saved filter with this name already exists",
		ErrTableViewFailed:    "Could not save the table view",
	},
	i18n.FR: {
		ErrTableViewNotFound:  "Saved view not found",
		ErrTableViewInvalid:   "The saved view is invalid",
		ErrTableViewLimit:     "You have reached the maximum of 50 saved filters for this table",
		ErrTableViewNameTaken: "A saved filter with this name already exists",
		ErrTableViewFailed:    "Could not save the table view",
	},
	i18n.PT: {
		ErrTableViewNotFound:  "Saved view not found",
		ErrTableViewInvalid:   "The saved view is invalid",
		ErrTableViewLimit:     "You have reached the maximum of 50 saved filters for this table",
		ErrTableViewNameTaken: "A saved filter with this name already exists",
		ErrTableViewFailed:    "Could not save the table view",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("table_views", table_viewsMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
