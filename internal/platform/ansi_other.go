//go:build !windows

package platform

// decodeANSI returns text as it is: outside Windows, a program prints the
// bytes of the language of the system, which are UTF-8.
func decodeANSI(text string) string {
	return text
}
