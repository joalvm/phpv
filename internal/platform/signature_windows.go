package platform

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// cmsgSignerCertInfoParam is CMSG_SIGNER_CERT_INFO_PARAM, which asks
// CryptMsgGetParam for the issuer and the serial number of the
// certificate of a signer of a message.
const cmsgSignerCertInfoParam = 7

// VerifySignature checks that the file at path carries an Authenticode
// signature of its own that Windows trusts, and that the certificate that
// made it names signer, like Microsoft Corporation, as its simple display
// name. A file signed only through a catalog, as many files of Windows
// are, has no signature of its own and fails.
//
// Windows checks no revocation here, as in Microsoft's own example of the
// check: a revocation check needs the network and fails behind many
// proxies.
func VerifySignature(path, signer string) error {
	file, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return fmt.Errorf("check the signature of %s: %w", path, err)
	}

	if err := verifyTrust(file); err != nil {
		return fmt.Errorf("check the signature of %s: %w", path, err)
	}

	name, err := signerName(file)
	if err != nil {
		return fmt.Errorf("read the signer of %s: %w", path, err)
	}

	if name != signer {
		return fmt.Errorf("check the signature of %s: the signer is %q, not %q", path, name, signer)
	}

	return nil
}

// verifyTrust checks the signature of file with WinVerifyTrustEx, then
// frees what the check kept.
func verifyTrust(file *uint16) error {
	data := windows.WinTrustData{
		Size:             uint32(unsafe.Sizeof(windows.WinTrustData{})),
		UIChoice:         windows.WTD_UI_NONE,
		RevocationChecks: windows.WTD_REVOKE_NONE,
		UnionChoice:      windows.WTD_CHOICE_FILE,
		StateAction:      windows.WTD_STATEACTION_VERIFY,
		FileOrCatalogOrBlobOrSgnrOrCert: unsafe.Pointer(&windows.WinTrustFileInfo{
			Size:     uint32(unsafe.Sizeof(windows.WinTrustFileInfo{})),
			FilePath: file,
		}),
	}

	err := windows.WinVerifyTrustEx(windows.InvalidHWND, &windows.WINTRUST_ACTION_GENERIC_VERIFY_V2, &data)
	if err != nil {
		err = fmt.Errorf("verify the Authenticode signature: %w", err)
	}

	data.StateAction = windows.WTD_STATEACTION_CLOSE
	if closeErr := windows.WinVerifyTrustEx(windows.InvalidHWND, &windows.WINTRUST_ACTION_GENERIC_VERIFY_V2, &data); closeErr != nil {
		err = errors.Join(err, fmt.Errorf("free the state of the check: %w", closeErr))
	}

	return err
}

// signerName returns the simple display name of the certificate that
// signed file. It finds that certificate among those of the signature by
// the issuer and the serial number that the signer gives: a name read
// from any other certificate would let a file carry Microsoft's
// certificate beside the one that signed it.
func signerName(file *uint16) (name string, err error) {
	var (
		encoding uint32
		store    windows.Handle
		msg      windows.Handle
	)

	err = windows.CryptQueryObject(windows.CERT_QUERY_OBJECT_FILE, unsafe.Pointer(file),
		windows.CERT_QUERY_CONTENT_FLAG_PKCS7_SIGNED_EMBED, windows.CERT_QUERY_FORMAT_FLAG_BINARY, 0,
		&encoding, nil, nil, &store, &msg, nil)
	if err != nil {
		return "", fmt.Errorf("read the signature: %w", err)
	}

	defer func() { err = errors.Join(err, closeStore(store), closeMessage(msg)) }()

	signer, err := signerCertInfo(msg)
	if err != nil {
		return "", err
	}

	cert, err := windows.CertFindCertificateInStore(store, encoding, 0, windows.CERT_FIND_SUBJECT_CERT, unsafe.Pointer(signer), nil)
	if err != nil {
		return "", fmt.Errorf("find the certificate of the signer: %w", err)
	}

	defer func() { err = errors.Join(err, freeCertificate(cert)) }()

	return certificateName(cert), nil
}

// signerCertInfo returns the issuer and the serial number of the first
// signer of msg, the one an Authenticode signature has, in a CERT_INFO
// whose other fields are empty. Its blobs point into the buffer that
// holds it, which lives as long as the CERT_INFO.
func signerCertInfo(msg windows.Handle) (*windows.CertInfo, error) {
	getParam := windows.NewLazySystemDLL("crypt32.dll").NewProc("CryptMsgGetParam")
	if err := getParam.Find(); err != nil {
		return nil, fmt.Errorf("read the signer: %w", err)
	}

	var size uint32

	ok, _, err := getParam.Call(uintptr(msg), cmsgSignerCertInfoParam, 0, 0, uintptr(unsafe.Pointer(&size)))
	if ok == 0 {
		return nil, fmt.Errorf("read the size of the signer: %w", err)
	}

	// uint64 words keep the CERT_INFO at the start of the buffer aligned.
	buffer := make([]uint64, (uintptr(size)+7)/8)

	ok, _, err = getParam.Call(uintptr(msg), cmsgSignerCertInfoParam, 0, uintptr(unsafe.Pointer(&buffer[0])), uintptr(unsafe.Pointer(&size)))
	if ok == 0 {
		return nil, fmt.Errorf("read the signer: %w", err)
	}

	return (*windows.CertInfo)(unsafe.Pointer(&buffer[0])), nil
}

// certificateName returns the simple display name of cert, like
// Microsoft Corporation: its common name, or the first name Windows
// finds when it has none.
func certificateName(cert *windows.CertContext) string {
	size := windows.CertGetNameString(cert, windows.CERT_NAME_SIMPLE_DISPLAY_TYPE, 0, nil, nil, 0)
	name := make([]uint16, size)
	windows.CertGetNameString(cert, windows.CERT_NAME_SIMPLE_DISPLAY_TYPE, 0, nil, &name[0], size)

	return windows.UTF16ToString(name)
}

func closeStore(store windows.Handle) error {
	if err := windows.CertCloseStore(store, 0); err != nil {
		return fmt.Errorf("close the certificates of the signature: %w", err)
	}

	return nil
}

// closeMessage frees msg with CryptMsgClose, which
// golang.org/x/sys/windows does not declare.
func closeMessage(msg windows.Handle) error {
	cryptMsgClose := windows.NewLazySystemDLL("crypt32.dll").NewProc("CryptMsgClose")
	if err := cryptMsgClose.Find(); err != nil {
		return fmt.Errorf("close the signature: %w", err)
	}

	if ok, _, err := cryptMsgClose.Call(uintptr(msg)); ok == 0 {
		return fmt.Errorf("close the signature: %w", err)
	}

	return nil
}

func freeCertificate(cert *windows.CertContext) error {
	if err := windows.CertFreeCertificateContext(cert); err != nil {
		return fmt.Errorf("free the certificate of the signer: %w", err)
	}

	return nil
}
