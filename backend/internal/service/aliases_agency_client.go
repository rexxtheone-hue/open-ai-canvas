package service

import "yingce/backend/internal/app"

type (
	AgencyClientRequest = app.AgencyClientRequest
	AgencyMemberRequest = app.AgencyMemberRequest
	AgencyStatement     = app.AgencyStatement
	AgencyTopupRequest  = app.AgencyTopupRequest
)

var AgencyStatementCSV = app.AgencyStatementCSV
