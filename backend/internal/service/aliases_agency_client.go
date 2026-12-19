package service

import "yingce/backend/internal/app"

type (
	AgencyClientRequest     = app.AgencyClientRequest
	AgencyMemberRequest     = app.AgencyMemberRequest
	AgencyStatement         = app.AgencyStatement
	AgencyTopupRequest      = app.AgencyTopupRequest
	AgencyTopupOrderRequest = app.AgencyTopupOrderRequest
)

var AgencyStatementCSV = app.AgencyStatementCSV
