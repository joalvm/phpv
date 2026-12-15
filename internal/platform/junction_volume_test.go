package platform

import (
	"errors"
	"testing"
)

func TestJunctionsSupported_NeedsReparsePointsOnALocalVolume(t *testing.T) {
	t.Parallel()

	const (
		driveFixed     = 3
		driveRemovable = 2
		driveUnknown   = 0
		otherFlags     = 0x0000_0003
	)

	tests := []struct {
		name      string
		flags     uint32
		driveType uint32
		want      bool
	}{
		{name: "reparse_points_on_a_fixed_drive", flags: fileSupportsReparsePoints | otherFlags, driveType: driveFixed, want: true},
		{name: "reparse_points_on_a_removable_drive", flags: fileSupportsReparsePoints, driveType: driveRemovable, want: true},
		{name: "reparse_points_on_a_drive_of_unknown_type", flags: fileSupportsReparsePoints, driveType: driveUnknown, want: true},
		{name: "reparse_points_on_a_network_drive", flags: fileSupportsReparsePoints | otherFlags, driveType: driveRemote, want: false},
		{name: "no_reparse_points_on_a_fixed_drive", flags: otherFlags, driveType: driveFixed, want: false},
		{name: "no_reparse_points_at_all", flags: 0, driveType: driveFixed, want: false},
		{name: "no_reparse_points_on_a_network_drive", flags: otherFlags, driveType: driveRemote, want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := junctionsSupported(tc.flags, tc.driveType); got != tc.want {
				t.Errorf("junctionsSupported(%#x, %d) = %v, want %v", tc.flags, tc.driveType, got, tc.want)
			}
		})
	}
}

func TestJunctionUnsupportedError_NamesTheFolder(t *testing.T) {
	t.Parallel()

	err := error(&JunctionUnsupportedError{Folder: `E:\phpv`})

	if got, want := err.Error(), `E:\phpv is on a volume that cannot hold junctions`; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}

	if _, ok := errors.AsType[*JunctionUnsupportedError](err); !ok {
		t.Errorf("errors.AsType[*JunctionUnsupportedError](%v) = false, want true", err)
	}
}
