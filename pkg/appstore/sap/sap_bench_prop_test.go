package sap

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"testing"
	"testing/quick"
)

func newSyntheticTestSession(seed uint32) *Session {
	state := seed
	if state == 0 {
		state = 0x53595031
	}
	nextWord := func() uint32 {
		state ^= state << 13
		state ^= state >> 17
		state ^= state << 5
		return state
	}
	genBytes := func(n int) []byte {
		out := make([]byte, n)
		for i := range n {
			out[i] = byte(nextWord())
		}
		return out
	}

	source := genBytes(576)
	source[0xfa] = source[0xca] ^ 10
	source[0xf3] = source[0xc3] ^ 147
	var words [624]uint32
	for i := range 624 {
		words[i] = nextWord()
	}
	return &Session{
		Source:    source,
		F2Input1:  genBytes(16),
		F2Input2:  genBytes(16),
		F2Tail:    genBytes(7),
		F3:        genBytes(159),
		Random:    &Random{Words: words, Cursor: 624},
		Seed30:    nextWord(),
		Seed54:    nextWord(),
		F1Address: 0x34500044,
		IVAddress: 0xeed00050,
	}
}

// Property: Random.Fill(count) always returns exactly `count` bytes and NONE of them are zero.
func TestSAPRandomFillNonZeroProperty(t *testing.T) {
	tables, err := LoadTables()
	if err != nil {
		t.Fatalf("LoadTables: %v", err)
	}
	prop := func(seed, addr uint32, mask byte, rawCount uint8) bool {
		if seed == 0 {
			seed = 1
		}
		count := int(rawCount%64) + 1
		rnd := &Random{}
		if _, err := rnd.Initialize([3]uint32{seed, seed ^ 0x9e3779b9, seed + 1}, 1700000000, seed%1000000, tables); err != nil {
			return false
		}
		out := rnd.Fill(seed, addr, &tables.raw.IVWhiten, mask, count)
		if len(out) != count {
			return false
		}
		for _, b := range out {
			if b == 0 {
				return false
			}
		}
		return true
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 100}); err != nil {
		t.Fatalf("Random.Fill non-zero property violated: %v", err)
	}
}

// Property: Signer.Sign(body) always emits version 2, 16-byte IV, 16-byte tag, and 16-byte-aligned blob (501 bytes for 159-byte F3 + 23-byte F2).
func TestSAPSignerFormatProperty(t *testing.T) {
	prop := func(seed uint32, body []byte) bool {
		sess := newSyntheticTestSession(seed)
		signer, err := CreateSigner(sess, 7)
		if err != nil {
			return false
		}
		sig, err := signer.Sign(body)
		if err != nil {
			return false
		}
		if len(sig) < 37 || sig[0] != 2 {
			return false
		}
		blobLen := int(binary.BigEndian.Uint32(sig[33:37]))
		if blobLen%16 != 0 || len(sig) != 37+blobLen {
			return false
		}
		// Blob version must be 3 and platform must be 7.
		return sig[37] == 3 && binary.BigEndian.Uint32(sig[38:42]) == 7
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 50}); err != nil {
		t.Fatalf("Signer.Sign format property violated: %v", err)
	}
}

// Property: CreateCipher rejects any block != 16 bytes and any source != 576 bytes.
func TestSAPCipherBoundsProperty(t *testing.T) {
	tables, err := LoadTables()
	if err != nil {
		t.Fatalf("LoadTables: %v", err)
	}
	sess := newSyntheticTestSession(0x12345678)
	enc, err := CreateCipher(sess.Source, tables)
	if err != nil {
		t.Fatalf("CreateCipher: %v", err)
	}
	for n := range 33 {
		_, err := enc(make([]byte, n))
		if (n == 16) != (err == nil) {
			t.Fatalf("block len %d: got err=%v, want err==nil iff n==16", n, err)
		}
	}
	for _, n := range []int{0, 1, 575, 577, 1024} {
		if _, err := CreateCipher(make([]byte, n), tables); err == nil {
			t.Fatalf("CreateCipher accepted invalid source length %d", n)
		}
	}
}

func FuzzSAPHandshakeComplete(f *testing.F) {
	var fixture handshakeFixture
	if err := json.Unmarshal(handshakeFixtureJSON, &fixture); err == nil && len(fixture.Cases) > 0 {
		if reply, err := hex.DecodeString(fixture.Cases[0].Reply); err == nil {
			f.Add(reply)
		}
	}
	f.Add([]byte{})
	f.Add(make([]byte, 64))

	certBytes, err := hex.DecodeString(fixture.Certificate)
	if err != nil {
		f.Fatalf("decode cert: %v", err)
	}
	tc := fixture.Cases[0]
	sec := uint32(tc.Seconds)
	usec := tc.Microseconds
	hs, err := CreateHandshake(certBytes, &tc.Entropy, &sec, &usec)
	if err != nil {
		f.Fatalf("CreateHandshake: %v", err)
	}

	f.Fuzz(func(t *testing.T, reply []byte) {
		_, _ = hs.Complete(reply)
	})
}

func BenchmarkSAPSignerSign(b *testing.B) {
	sess := newSyntheticTestSession(0x53595031)
	signer, err := CreateSigner(sess, 7)
	if err != nil {
		b.Fatalf("CreateSigner: %v", err)
	}
	body := sha256.New().Sum(nil)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		sig, err := signer.Sign(body)
		if err != nil {
			b.Fatal(err)
		}
		if len(sig) != 501 {
			b.Fatalf("unexpected len %d", len(sig))
		}
	}
}

func BenchmarkSAPRandomF1(b *testing.B) {
	tables, err := LoadTables()
	if err != nil {
		b.Fatalf("LoadTables: %v", err)
	}
	sess := newSyntheticTestSession(0x53595031)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		out := sess.Random.F1(sess.Seed30, sess.F1Address, tables)
		if len(out) != 256 {
			b.Fatalf("unexpected len %d", len(out))
		}
	}
}
