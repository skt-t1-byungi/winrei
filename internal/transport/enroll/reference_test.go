package enroll

import (
	"bytes"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"math/big"
	"net"
	"reflect"
	"testing"
)

// reference is a second SPAKE2 A side written from RFC 9382 section 3.3 for
// comparison only. It shares no code with the provider and is not constant
// time. Changing the provider must not change what this peer accepts.
type reference struct{ w, x *big.Int }

var curve = elliptic.P256()

func constant(s string) (x, y *big.Int) {
	b, _ := hex.DecodeString(s)
	return elliptic.UnmarshalCompressed(curve, b)
}

// blind returns w*C + s*P for the RFC constant C.
func blind(c string, w, s *big.Int) []byte {
	x, y := constant(c)
	x, y = curve.ScalarMult(x, y, w.Bytes())
	gx, gy := curve.ScalarBaseMult(s.Bytes())
	x, y = curve.Add(x, y, gx, gy)
	return elliptic.Marshal(curve, x, y)
}

const (
	constM = "02886e2f97ace46e55ba9dd7242579f2993b64e16ef3dcab95afd497333d8fa12f"
	constN = "03d8bbd6c639c62937b04d997f38c3770719c629d7014d49a24b4f98baa1292b49"
)

func (r reference) start() []byte { return blind(constM, r.w, r.x) }

// finish returns Hash(TT) and both confirmations.
func (r reference) finish(idA, idB, pB []byte) (hash [32]byte, cA, cB []byte) {
	nx, ny := constant(constN)
	nx, ny = curve.ScalarMult(nx, ny, r.w.Bytes())
	x, y := elliptic.Unmarshal(curve, pB)
	x, y = curve.Add(x, y, nx, new(big.Int).Sub(curve.Params().P, ny))
	x, y = curve.ScalarMult(x, y, r.x.Bytes())
	k := elliptic.Marshal(curve, x, y)
	var tt []byte
	for _, part := range [][]byte{idA, idB, r.start(), pB, k, r.w.FillBytes(make([]byte, 32))} {
		tt = append(binary.LittleEndian.AppendUint64(tt, uint64(len(part))), part...)
	}
	hash = sha256.Sum256(tt)
	kc, _ := hkdf.Key(sha256.New, hash[16:], nil, "ConfirmationKeys", 32)
	mac := func(key []byte) []byte { h := hmac.New(sha256.New, key); h.Write(tt); return h.Sum(nil) }
	return hash, mac(kc[:16]), mac(kc[16:])
}

// RFC 9382 Appendix B, the first P-256 vector.
func TestReferenceVector(t *testing.T) {
	n := func(s string) *big.Int { v, _ := new(big.Int).SetString(s, 16); return v }
	r := reference{n("2ee57912099d31560b3a44b1184b9b4866e904c49d12ac5042c97dca461b1a5f"), n("43dd0fd7215bdcb482879fca3220c6a968e66d70b1356cac18bb26c84a78d729")}
	pB := blind(constN, r.w, n("dcb60106f276b02606d8ef0a328c02e4b629f84f89786af5befb0bc75b6e66be"))
	hash, _, _ := r.finish([]byte("server"), []byte("client"), pB)
	if hex.EncodeToString(r.start()) != "04a56fa807caaa53a4d28dbb9853b9815c61a411118a6fe516a8798434751470f9010153ac33d0d5f2047ffdb1a3e42c9b4e6be662766e1eeb4116988ede5f912c" ||
		hex.EncodeToString(pB) != "0406557e482bd03097ad0cbaa5df82115460d951e3451962f1eaf4367a420676d09857ccbc522686c83d1852abfa8ed6e4a1155cf8f1543ceca528afb591a1e0b7" ||
		hex.EncodeToString(hash[:]) != "0e0672dc86f8e45565d338b0540abe6915bdf72e2b35b5c9e5663168e960a91b" {
		t.Fatal("reference differs from RFC 9382")
	}
}

// The full transcript, both identities, the password profile and both
// confirmations must agree between the provider and the reference.
func TestReferencePeer(t *testing.T) {
	m, p := fixture(t)
	a, b := net.Pipe()
	defer a.Close()
	type result struct {
		mac Mac
		err error
	}
	done := make(chan result, 1)
	go func() { mac, _, err := Host(t.Context(), b, "012345", p, allow); done <- result{mac, err} }()
	var o offer
	if err := read(a, &o); err != nil {
		t.Fatal(err)
	}
	pw, err := password("012345", o.Salt)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(pw)
	x, err := rand.Int(rand.Reader, curve.Params().N)
	if err != nil {
		t.Fatal(err)
	}
	r := reference{new(big.Int).Mod(new(big.Int).SetBytes(digest[:]), curve.Params().N), x}
	req := request{bind("A"), m}
	if write(a, req) != nil || write(a, pointA{r.start()}) != nil {
		t.Fatal("rejected point")
	}
	var pb pointB
	if err := read(a, &pb); err != nil {
		t.Fatal(err)
	}
	idA, _ := encode(req)
	idB, _ := encode(o)
	_, cA, cB := r.finish(idA, idB, pb.PB)
	var cb confirmB
	if write(a, confirmA{cA}) != nil || read(a, &cb) != nil || !bytes.Equal(cb.CB, cB) {
		t.Fatal("confirmation differs from RFC 9382")
	}
	if read(a, &commitB{}) != nil || write(a, nonceA{make([]byte, 32)}) != nil || read(a, &nonceB{}) != nil {
		t.Fatal("no check value")
	}
	if got := <-done; got.err != nil || !reflect.DeepEqual(got.mac, m) {
		t.Fatal(got.err)
	}
	b.Close()
}
