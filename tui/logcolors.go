package tui

import "github.com/castrowithcee/qatlas-kit/logline"

// logRole is the role of the text view a section of a log line is drawn in.
func logRole(r logline.Role) TextRole {
	switch r {
	case logline.RoleDim:
		return TextRoleComment
	case logline.RoleInfo:
		return TextRoleInfo
	case logline.RoleOK:
		return TextRoleOK
	case logline.RoleWarn:
		return TextRoleWarn
	case logline.RoleFail:
		return TextRoleFail
	case logline.RoleSource:
		return TextRoleKeyword
	case logline.RoleAddress:
		return TextRoleType
	case logline.RoleString:
		return TextRoleString
	case logline.RoleNumber:
		return TextRoleNumber
	}
	return TextRolePlain
}

// logRoles are the roles of the characters of text, nil where all are plain.
func logRoles(text string) []TextRole {
	spans := logline.Spans(text)
	if len(spans) == 0 {
		return nil
	}
	var roles []TextRole
	next := 0
	for i := range text {
		for next < len(spans) && spans[next].End <= i {
			next++
		}
		role := TextRolePlain
		if next < len(spans) && spans[next].Start <= i {
			role = logRole(spans[next].Role)
		}
		roles = append(roles, role)
	}
	return roles
}
