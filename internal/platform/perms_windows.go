//go:build windows

package platform

import (
	"errors"
	"fmt"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// CheckPrivateFile reports an *InsecureFileError when the file's DACL grants
// access to anyone other than its owner, the current user, SYSTEM or the
// Administrators group. A missing (null) DACL grants everyone access.
func CheckPrivateFile(path string) error {
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return fmt.Errorf("check permissions of %s: %w", path, err)
	}
	user, err := currentUserSID()
	if err != nil {
		return err
	}
	others, err := foreignGrantees(sd, allowedSIDs(sd, user))
	if err != nil {
		return fmt.Errorf("check permissions of %s: %w", path, err)
	}
	if len(others) == 0 {
		return nil
	}
	return insecureACLError(path, user, others)
}

// FixPrivateFile replaces the file's DACL with one protected (not inherited)
// entry giving the current user full control.
func FixPrivateFile(path string) error {
	user, err := currentUserSID()
	if err != nil {
		return err
	}
	acl, err := windows.ACLFromEntries([]windows.EXPLICIT_ACCESS{{
		AccessPermissions: windows.GENERIC_ALL,
		AccessMode:        windows.SET_ACCESS,
		Inheritance:       windows.NO_INHERITANCE,
		Trustee: windows.TRUSTEE{
			TrusteeForm:  windows.TRUSTEE_IS_SID,
			TrusteeType:  windows.TRUSTEE_IS_USER,
			TrusteeValue: windows.TrusteeValueFromSID(user),
		},
	}}, nil)
	if err != nil {
		return fmt.Errorf("fix permissions of %s: %w", path, err)
	}
	err = windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		nil, nil, acl, nil)
	if err != nil {
		return fmt.Errorf("fix permissions of %s: %w", path, err)
	}
	return nil
}

func currentUserSID() (*windows.SID, error) {
	tu, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, fmt.Errorf("read current user: %w", err)
	}
	return tu.User.Sid, nil
}

// allowedSIDs lists who may hold access to a private file.
func allowedSIDs(sd *windows.SECURITY_DESCRIPTOR, user *windows.SID) []*windows.SID {
	allowed := []*windows.SID{user}
	if owner, _, err := sd.Owner(); err == nil && owner != nil {
		allowed = append(allowed, owner)
	}
	for _, t := range []windows.WELL_KNOWN_SID_TYPE{windows.WinLocalSystemSid, windows.WinBuiltinAdministratorsSid} {
		if sid, err := windows.CreateWellKnownSid(t); err == nil {
			allowed = append(allowed, sid)
		}
	}
	return allowed
}

// foreignGrantees returns the SIDs that an access-allowed entry of the DACL
// grants access to and that are not in allowed.
func foreignGrantees(sd *windows.SECURITY_DESCRIPTOR, allowed []*windows.SID) ([]*windows.SID, error) {
	dacl, _, err := sd.DACL()
	if errors.Is(err, windows.ERROR_OBJECT_NOT_FOUND) || (err == nil && dacl == nil) {
		everyone, err := windows.CreateWellKnownSid(windows.WinWorldSid)
		return []*windows.SID{everyone}, err
	}
	if err != nil {
		return nil, err
	}
	var others []*windows.SID
	for i := range uint32(dacl.AceCount) {
		sid, err := grantee(dacl, i)
		if err != nil {
			return nil, err
		}
		if sid != nil && !containsSID(allowed, sid) && !containsSID(others, sid) {
			others = append(others, sid)
		}
	}
	return others, nil
}

// grantee returns the SID an entry grants access to on the file itself, or nil
// for deny entries and entries that only apply to children.
func grantee(dacl *windows.ACL, index uint32) (*windows.SID, error) {
	var ace *windows.ACCESS_ALLOWED_ACE
	if err := windows.GetAce(dacl, index, &ace); err != nil {
		return nil, err
	}
	if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE || ace.Header.AceFlags&windows.INHERIT_ONLY_ACE != 0 {
		return nil, nil
	}
	sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
	return sid.Copy()
}

func containsSID(list []*windows.SID, sid *windows.SID) bool {
	for _, s := range list {
		if s.Equals(sid) {
			return true
		}
	}
	return false
}

func insecureACLError(path string, user *windows.SID, others []*windows.SID) error {
	names := make([]string, len(others))
	removes := make([]string, len(others))
	for i, sid := range others {
		names[i] = accountName(sid)
		removes[i] = "*" + sid.String()
	}
	fix := fmt.Sprintf(`icacls "%s" /inheritance:r /grant:r *%s:F /remove:g %s`,
		path, user.String(), strings.Join(removes, " "))
	return &InsecureFileError{
		Path:    path,
		Problem: "grants access to " + strings.Join(names, ", ") + "; only you may access it",
		Fix:     fix,
	}
}

func accountName(sid *windows.SID) string {
	account, domain, _, err := sid.LookupAccount("")
	switch {
	case err != nil:
		return sid.String()
	case domain == "":
		return account
	default:
		return domain + `\` + account
	}
}
