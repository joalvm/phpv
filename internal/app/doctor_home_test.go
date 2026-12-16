package app_test

import (
	"os"

	"github.com/joalvm/phpv/internal/platform"
)

// doctorUserSID is the SID of the user of the Windows of a doctor machine.
const doctorUserSID = "S-1-5-21-1111111111-2222222222-3333333333-1001"

// readFolderAccess stands in for platform.ReadFolderAccess: the access list
// of the temporary folder of the machine that runs the tests is no fact of
// the test, so the machine says who can change its phpv folder, once the
// folder exists.
func (m machine) readFolderAccess(folder string) (platform.FolderAccess, error) {
	if _, err := os.Stat(folder); err != nil {
		return platform.FolderAccess{}, err
	}

	return platform.FolderAccess{User: doctorUserSID, Others: m.open}, nil
}
