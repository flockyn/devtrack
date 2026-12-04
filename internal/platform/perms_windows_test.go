//go:build windows

package platform

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
)

func writePrivateFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config")
	require.NoError(t, os.WriteFile(path, []byte("token = \"secret\"\n"), 0o600))
	require.NoError(t, FixPrivateFile(path))
	return path
}

// grantEveryoneRead adds an explicit read entry for Everyone to the file's DACL.
func grantEveryoneRead(t *testing.T, path string) {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	require.NoError(t, err)
	current, _, err := sd.DACL()
	require.NoError(t, err)
	everyone, err := windows.CreateWellKnownSid(windows.WinWorldSid)
	require.NoError(t, err)
	acl, err := windows.ACLFromEntries([]windows.EXPLICIT_ACCESS{{
		AccessPermissions: windows.GENERIC_READ,
		AccessMode:        windows.GRANT_ACCESS,
		Inheritance:       windows.NO_INHERITANCE,
		Trustee: windows.TRUSTEE{
			TrusteeForm:  windows.TRUSTEE_IS_SID,
			TrusteeType:  windows.TRUSTEE_IS_WELL_KNOWN_GROUP,
			TrusteeValue: windows.TrusteeValueFromSID(everyone),
		},
	}}, current)
	require.NoError(t, err)
	require.NoError(t, windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION, nil, nil, acl, nil))
}

func TestCheckPrivateFileAcceptsOwnerOnly(t *testing.T) {
	assert.NoError(t, CheckPrivateFile(writePrivateFile(t)))
}

func TestCheckPrivateFileRejectsEveryone(t *testing.T) {
	path := writePrivateFile(t)
	grantEveryoneRead(t, path)

	err := CheckPrivateFile(path)
	var insecure *InsecureFileError
	require.ErrorAs(t, err, &insecure)
	user, err := currentUserSID()
	require.NoError(t, err)
	assert.Equal(t, path, insecure.Path)
	assert.Equal(t,
		`icacls "`+path+`" /inheritance:r /grant:r *`+user.String()+`:F /remove:g *S-1-1-0`,
		insecure.Fix)
	assert.Contains(t, insecure.Error(), "fix it with: icacls")
}

func TestFixPrivateFileRemovesOtherAccess(t *testing.T) {
	path := writePrivateFile(t)
	grantEveryoneRead(t, path)
	require.Error(t, CheckPrivateFile(path))

	require.NoError(t, FixPrivateFile(path))
	require.NoError(t, CheckPrivateFile(path))
}

func TestCheckPrivateFileMissing(t *testing.T) {
	assert.Error(t, CheckPrivateFile(filepath.Join(t.TempDir(), "missing")))
}

func TestFixPrivateFileMissing(t *testing.T) {
	assert.Error(t, FixPrivateFile(filepath.Join(t.TempDir(), "missing")))
}
