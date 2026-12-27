// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package crypto

import (
	"bytes"
	"errors"
	"io"
	"strings"

	"filippo.io/age"
)

// ErrCode means a code that does not open what it should.
var ErrCode = errors.New("the code is wrong")

// codeWork is the work of trying one code, as a power of two. The codes are random and so long that
// nobody can try them all, however little work each is, so it is kept small for small machines: 16 MB.
const codeWork = 14

// WithCode encrypts a small secret with a code. The code must be random and long, 100 bits or more.
func WithCode(code string, secret []byte) ([]byte, error) {
	r, err := age.NewScryptRecipient(code)
	if err != nil {
		return nil, err
	}
	r.SetWorkFactor(codeWork)
	var out bytes.Buffer
	w, err := age.Encrypt(&out, r)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(secret); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// OpenCode reverses WithCode.
func OpenCode(code string, b []byte) ([]byte, error) {
	if code == "" {
		return nil, ErrCode
	}
	i, err := age.NewScryptIdentity(code)
	if err != nil {
		return nil, err
	}
	i.SetMaxWorkFactor(codeWork)
	r, err := age.Decrypt(bytes.NewReader(b), i)
	if errors.As(err, new(*age.NoIdentityMatchError)) {
		return nil, ErrCode
	}
	if err != nil {
		return nil, err
	}
	return io.ReadAll(r)
}

const bech32Letters = "qpzry9x8gf2tvdw0s3jn54khce6mua7l"

// bech32 writes bytes in the form in which age reads its keys (BIP 173), in capitals. kind is what the text
// begins with, also in capitals.
func bech32(kind string, b []byte) string {
	five := make([]byte, 0, len(b)*8/5+1)
	acc, bits := 0, 0
	for _, c := range b {
		acc, bits = acc<<8|int(c), bits+8
		for ; bits >= 5; bits -= 5 {
			five = append(five, byte(acc>>(bits-5)&31))
		}
		acc &= 1<<bits - 1
	}
	if bits > 0 {
		five = append(five, byte(acc<<(5-bits)&31))
	}

	sum := uint32(1)
	add := func(v byte) {
		top := sum >> 25
		sum = sum&0x1ffffff<<5 ^ uint32(v)
		for i, g := range [5]uint32{0x3b6a57b2, 0x26508e6d, 0x1ea119fa, 0x3d4233dd, 0x2a1462b3} {
			if top>>i&1 == 1 {
				sum ^= g
			}
		}
	}
	low := strings.ToLower(kind)
	for i := range len(low) {
		add(low[i] >> 5)
	}
	add(0)
	for i := range len(low) {
		add(low[i] & 31)
	}
	for _, v := range five {
		add(v)
	}
	for range 6 {
		add(0)
	}
	sum ^= 1

	var out strings.Builder
	out.WriteString(low + "1")
	for _, v := range five {
		out.WriteByte(bech32Letters[v])
	}
	for i := range 6 {
		out.WriteByte(bech32Letters[sum>>(5*(5-i))&31])
	}
	return strings.ToUpper(out.String())
}
