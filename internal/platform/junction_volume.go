package platform

// fileSupportsReparsePoints is the file system flag
// FILE_SUPPORTS_REPARSE_POINTS of GetVolumeInformationW: the volume can
// hold reparse points, and a junction is one.
const fileSupportsReparsePoints uint32 = 0x80

// driveRemote is the drive type DRIVE_REMOTE of GetDriveTypeW: a network
// drive. A junction links folders of local volumes only.
const driveRemote uint32 = 4

// junctionsSupported reports whether a volume with the file system flags
// and the drive type that Windows gives for it holds junctions: it can hold
// reparse points and it is no network drive.
func junctionsSupported(flags, driveType uint32) bool {
	return flags&fileSupportsReparsePoints != 0 && driveType != driveRemote
}
