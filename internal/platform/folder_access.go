package platform

// Account is an account that Windows knows by a SID.
type Account struct {
	// Name is the account as Windows names it, <domain>\<name>, or the name
	// alone when the account has no domain. It is empty when Windows has no
	// name for the SID.
	Name string

	// SID is the account as text, like S-1-1-0.
	SID string
}

// FolderAccess is who may change a folder, as ReadFolderAccess reads it.
type FolderAccess struct {
	// User is the SID of the user of this process.
	User string

	// Others are the accounts, besides the user and the accounts that
	// Windows itself runs as, whose entry in the access list of the folder
	// grants a right that changes it. Each account is listed once, sorted by
	// SID as text.
	Others []Account
}
