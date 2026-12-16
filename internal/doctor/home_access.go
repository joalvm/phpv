package doctor

import (
	"errors"
	"io/fs"
	"strings"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/platform"
)

// homeAccess checks that no account but the user, SYSTEM and Administrators
// can change what the phpv folder holds, since an account that can replace
// a php.exe or a php.ini changes what the user runs next. It is skipped
// when the folder does not exist. A problem names the accounts, and its
// hint is the two icacls commands that leave the folder private: the check
// only reports, it never runs them or changes the access list.
func (s *Service) homeAccess() Result {
	const id = "home_access"

	folder := s.home.Root()

	access, err := s.opts.FolderAccess(folder)
	if errors.Is(err, fs.ErrNotExist) {
		return skip(id, say("no_home"))
	}

	if err != nil {
		return failed(id, err)
	}

	if len(access.Others) == 0 {
		return pass(id, say("home_access_ok"))
	}

	items := make([]string, 0, len(access.Others))

	for _, other := range access.Others {
		items = append(items, describeAccount(other))
	}

	message := say("home_access_open", folder, strings.Join(items, ", "))
	hint := say("home_access_open_hint", folder, folder, access.User)

	// The accounts are many, and a SID is long: the screen may break the line
	// after each comma.
	return problem(id, message, hint, items).onScreen(say("home_access_open", folder, console.List(items)),
		say("home_access_open_reset", folder), say("home_access_open_inherit", folder, access.User))
}

// describeAccount returns an account as the report names it: <name> (<SID>),
// or the SID alone when Windows has no name for it.
func describeAccount(account platform.Account) string {
	if account.Name == "" {
		return account.SID
	}

	return account.Name + " (" + account.SID + ")"
}
