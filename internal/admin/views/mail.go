// Package views renders the admin notice emails.
package views

import "fmt"

// SupportSubject is the subject of the notice owners get when staff enter their org.
func SupportSubject(org string) string { return "Staff opened a support session in " + org }

// SupportText is the plain-text support notice.
func SupportText(org, staff, reason, at string) string {
	return fmt.Sprintf("%s opened a read-only support session in %s at %s.\n\n"+
		"Reason: %s\n\n"+
		"Staff can view your organization's data for up to an hour and cannot change it. "+
		"Every session is recorded in your organization's activity.\n", staff, org, at, reason)
}
