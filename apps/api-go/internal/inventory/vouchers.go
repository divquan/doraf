package inventory

import (
	"crypto/rand"
	"fmt"
	"strings"

	"github.com/divquan/doraf/apps/api-go/internal/inventory/inventorydb"
	"github.com/divquan/doraf/apps/api-go/internal/platform/config"
	"github.com/divquan/doraf/apps/api-go/internal/platform/seal"
)

// Each batch has its own random data key, which encrypts the batch's vouchers.
// The master key encrypts the data keys (ADR-0012). Both formats, and the
// labels, are already in the database, so they must not change.
const (
	dataKeyLabel  = "dashchecker:voucher-batch-key:v1"
	serialLabel   = "dashchecker:voucher:serial:v1"
	pinLabel      = "dashchecker:voucher:pin:v1"
	keyVersion    = "master-key:v1"
	cryptoVersion = 1
	dataKeySize   = 32
)

// Voucher is what a buyer needs to check a result. Never log one.
type Voucher struct{ SerialNumber, PIN string }

// Sealed is a voucher as the database holds it.
type Sealed struct {
	ID, ProductID, BatchID string
	CryptoVersion          int32
	DataKey                []byte // encrypted
	Serial, PIN            SealedValue
}

type SealedValue struct{ Ciphertext, Nonce, Tag []byte }

// Open decrypts a voucher.
func Open(keys config.Keys, stored Sealed) (Voucher, error) {
	dataKey, err := seal.DecryptBytes(keys.VoucherMaster, dataKeyLabel, stored.DataKey)
	if err != nil {
		return Voucher{}, fmt.Errorf("data key of batch %s: %w", stored.BatchID, err)
	}
	defer clear(dataKey)
	open := func(field string, value SealedValue) (string, error) {
		packed := append(append(append([]byte{}, value.Nonce...), value.Tag...), value.Ciphertext...)
		text, err := seal.Decrypt(dataKey, stored.label(field), packed)
		if err != nil {
			return "", fmt.Errorf("%s of voucher %s: %w", field, stored.ID, err)
		}
		return text, nil
	}
	serial, err := open("serial", stored.Serial)
	if err != nil {
		return Voucher{}, err
	}
	pin, err := open("pin", stored.PIN)
	if err != nil {
		return Voucher{}, err
	}
	return Voucher{serial, pin}, nil
}

// label ties a value to its own row and column, so that one copied to another
// place does not decrypt.
func (s Sealed) label(field string) string {
	return fmt.Sprintf("dashchecker:voucher:%s:%s:%s:%s:v%d", s.ID, s.ProductID, s.BatchID, field, s.CryptoVersion)
}

// newDataKey returns a key and its encrypted form. Clear the key after use.
func newDataKey(keys config.Keys) (dataKey, encrypted []byte, err error) {
	dataKey = make([]byte, dataKeySize)
	rand.Read(dataKey)
	encrypted, err = seal.Encrypt(keys.VoucherMaster, dataKeyLabel, dataKey)
	return dataKey, encrypted, err
}

// protect turns a voucher into the row to store.
func protect(
	keys config.Keys, dataKey []byte, id, batchID, productID string, voucher Voucher,
) (none inventorydb.InsertVouchersParams, err error) {
	place := Sealed{ID: id, ProductID: productID, BatchID: batchID, CryptoVersion: cryptoVersion}
	serial, err := seal.Encrypt(dataKey, place.label("serial"), voucher.SerialNumber)
	if err != nil {
		return none, err
	}
	pin, err := seal.Encrypt(dataKey, place.label("pin"), voucher.PIN)
	if err != nil {
		return none, err
	}
	const tagEnd = seal.NonceSize + seal.TagSize
	return inventorydb.InsertVouchersParams{
		ID: id, BatchID: batchID, ProductID: productID, CryptoVersion: cryptoVersion,

		SerialNonce: serial[:seal.NonceSize], SerialAuthTag: serial[seal.NonceSize:tagEnd],
		SerialCiphertext: serial[tagEnd:], SerialKeyVersion: keyVersion,
		SerialFingerprint: serialFingerprint(keys, voucher.SerialNumber),
		SerialMask:        mask(strings.ToUpper(voucher.SerialNumber)),

		PinNonce: pin[:seal.NonceSize], PinAuthTag: pin[seal.NonceSize:tagEnd],
		PinCiphertext: pin[tagEnd:], PinKeyVersion: keyVersion,
		PinFingerprint: pinFingerprint(keys, voucher.PIN),
		PinMask:        mask(voucher.PIN),
	}, nil
}

// Fingerprints find duplicates without decrypting anything. Serial numbers that
// differ only in case are the same.
func serialFingerprint(keys config.Keys, serial string) []byte {
	return seal.Fingerprint(keys.VoucherFingerprint, serialLabel, strings.ToUpper(serial))
}

func pinFingerprint(keys config.Keys, pin string) []byte {
	return seal.Fingerprint(keys.VoucherFingerprint, pinLabel, pin)
}

// mask shows the last four characters after at least four stars.
func mask(value string) string {
	hidden := max(len(value)-4, 0)
	return strings.Repeat("*", max(hidden, 4)) + value[hidden:]
}
