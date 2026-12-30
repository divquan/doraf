package inventory

import (
	"bytes"
	"encoding/json/v2"
	"os"
	"testing"

	"github.com/divquan/doraf/apps/api/internal/platform/config"
)

var testKeys = config.Keys{
	VoucherMaster:      bytes.Repeat([]byte{1}, 32),
	VoucherFingerprint: bytes.Repeat([]byte{2}, 32),
}

// A saved batch, with made-up vouchers and the keys above. If this fails, the
// stored format changed, and vouchers already in a database cannot be read.
func TestReadsStoredVouchers(t *testing.T) {
	content, err := os.ReadFile("testdata/stored-batch.json")
	if err != nil {
		t.Fatal(err)
	}
	var batch struct {
		ProductID     string `json:"productId"`
		BatchID       string `json:"batchId"`
		CryptoVersion int32  `json:"cryptoVersion"`
		DataKey       []byte `json:"dataKey"`
		Vouchers      []struct {
			SerialNumber      string `json:"serialNumber"`
			PIN               string `json:"pin"`
			ID                string `json:"id"`
			SerialCiphertext  []byte `json:"serialCiphertext"`
			SerialNonce       []byte `json:"serialNonce"`
			SerialTag         []byte `json:"serialTag"`
			SerialFingerprint []byte `json:"serialFingerprint"`
			SerialMask        string `json:"serialMask"`
			PINCiphertext     []byte `json:"pinCiphertext"`
			PINNonce          []byte `json:"pinNonce"`
			PINTag            []byte `json:"pinTag"`
			PINFingerprint    []byte `json:"pinFingerprint"`
			PINMask           string `json:"pinMask"`
		} `json:"vouchers"`
	}
	if err := json.Unmarshal(content, &batch); err != nil || len(batch.Vouchers) == 0 {
		t.Fatal(err, len(batch.Vouchers))
	}
	for _, row := range batch.Vouchers {
		want := Voucher{row.SerialNumber, row.PIN}
		got, err := Open(testKeys, Sealed{
			ID: row.ID, ProductID: batch.ProductID, BatchID: batch.BatchID,
			CryptoVersion: batch.CryptoVersion, DataKey: batch.DataKey,
			Serial: SealedValue{row.SerialCiphertext, row.SerialNonce, row.SerialTag},
			PIN:    SealedValue{row.PINCiphertext, row.PINNonce, row.PINTag},
		})
		if err != nil || got != want {
			t.Fatalf("got %v, want %v: %v", got, want, err)
		}

		// The rest of the row must also be what this service would write.
		dataKey, _, err := newDataKey(testKeys)
		if err != nil {
			t.Fatal(err)
		}
		same, err := protect(testKeys, dataKey, row.ID, batch.BatchID, batch.ProductID, want)
		if err != nil || same.SerialMask != row.SerialMask || same.PinMask != row.PINMask ||
			!bytes.Equal(same.SerialFingerprint, row.SerialFingerprint) ||
			!bytes.Equal(same.PinFingerprint, row.PINFingerprint) {
			t.Fatalf("%v is stored differently: %v", want, err)
		}
	}
}

func TestOpenRefusesChangedRows(t *testing.T) {
	want := Voucher{"ABC1", "012345678901"}
	dataKey, encryptedKey, err := newDataKey(testKeys)
	if err != nil {
		t.Fatal(err)
	}
	row, err := protect(testKeys, dataKey, "voucher", "batch", "product", want)
	if err != nil {
		t.Fatal(err)
	}
	stored := Sealed{
		ID: "voucher", ProductID: "product", BatchID: "batch", CryptoVersion: cryptoVersion, DataKey: encryptedKey,
		Serial: SealedValue{row.SerialCiphertext, row.SerialNonce, row.SerialAuthTag},
		PIN:    SealedValue{row.PinCiphertext, row.PinNonce, row.PinAuthTag},
	}
	if got, err := Open(testKeys, stored); err != nil || got != want {
		t.Fatalf("got %v, %v", got, err)
	}
	for name, change := range map[string]func(*Sealed){
		"another voucher": func(s *Sealed) { s.ID = "other" },
		"another product": func(s *Sealed) { s.ProductID = "other" },
		"another batch":   func(s *Sealed) { s.BatchID = "other" },
		"swapped fields":  func(s *Sealed) { s.Serial, s.PIN = s.PIN, s.Serial },
		"another key":     func(s *Sealed) { s.DataKey = bytes.Repeat([]byte{1}, len(s.DataKey)) },
		"nothing":         func(s *Sealed) { s.PIN = SealedValue{} },
	} {
		changed := stored
		change(&changed)
		if got, err := Open(testKeys, changed); err == nil || got != (Voucher{}) {
			t.Errorf("%s: got %v, %v", name, got, err)
		}
	}
}
