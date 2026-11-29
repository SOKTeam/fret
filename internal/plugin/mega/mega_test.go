package mega

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/sokteam/fret/internal/plugin"
	"github.com/sokteam/fret/internal/plugin/plugintest"
)

func random(t *testing.T, n int) []byte {
	t.Helper()
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return b
}

func enc64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// sealAttrs encrypts attributes as a MEGA client would.
func sealAttrs(t *testing.T, name string, aesKey []byte) string {
	t.Helper()
	j, _ := json.Marshal(map[string]string{"n": name})
	raw := append([]byte("MEGA"), j...)
	for len(raw)%16 != 0 {
		raw = append(raw, 0)
	}
	block, _ := aes.NewCipher(aesKey)
	out := make([]byte, len(raw))
	cipher.NewCBCEncrypter(block, make([]byte, 16)).CryptBlocks(out, raw)
	return enc64(out)
}

// sealKey encrypts a node key with the folder key (AES-ECB).
func sealKey(t *testing.T, k, folderKey []byte) string {
	t.Helper()
	block, _ := aes.NewCipher(folderKey)
	out := make([]byte, len(k))
	for i := 0; i < len(k); i += 16 {
		block.Encrypt(out[i:i+16], k[i:i+16])
	}
	return enc64(out)
}

type fixture struct {
	h       *Hoster
	s       *plugintest.Server
	fileKey []byte // 32 bytes
	folder  []byte // 16 bytes
	plain   []byte
}

func setup(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{fileKey: random(t, 32), folder: random(t, 16), plain: random(t, 70_000)}
	aesKey, nonce := fileKey(f.fileKey)
	sealed := make([]byte, len(f.plain))
	keystream(aesKey, nonce)(0).XORKeyStream(sealed, f.plain)

	subKey := random(t, 16)
	rootKey := random(t, 16)
	f.s = plugintest.New(t)
	f.s.Handle("POST /cs", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var cmds []map[string]any
		_ = json.Unmarshal(body, &cmds)
		c := cmds[0]
		folder := r.URL.Query().Get("n")
		var out any
		switch {
		case c["a"] == "g" && c["p"] == "FILEH001":
			out = map[string]any{"s": len(f.plain), "at": sealAttrs(t, "film.mkv", aesKey), "g": f.s.URL + "/dl/1"}
		case c["a"] == "g" && c["p"] != nil:
			out = -9
		case c["a"] == "g" && folder == "FOLDH001" && c["n"] == "NODEH002":
			out = map[string]any{"s": len(f.plain), "at": sealAttrs(t, "inner.bin", aesKey), "g": f.s.URL + "/dl/1"}
		case c["a"] == "f" && folder == "FOLDH001":
			out = map[string]any{"f": []map[string]any{
				{"h": "ROOTH001", "p": "OWNERX01", "t": 1, "a": sealAttrs(t, "Holidays", rootKey), "k": "ROOTH001:" + sealKey(t, rootKey, f.folder)},
				{"h": "SUBH0001", "p": "ROOTH001", "t": 1, "a": sealAttrs(t, "day 1", subKey), "k": "ROOTH001:" + sealKey(t, subKey, f.folder)},
				{"h": "NODEH002", "p": "SUBH0001", "t": 0, "s": len(f.plain), "a": sealAttrs(t, "inner.bin", aesKey), "k": "OTHERX01:" + sealKey(t, f.fileKey, random(t, 16)) + "/ROOTH001:" + sealKey(t, f.fileKey, f.folder)},
			}}
		case c["a"] == "f":
			out = -9
		}
		b, _ := json.Marshal([]any{out})
		if folder == "QUOTAH01" {
			b = []byte("-17")
		}
		_, _ = w.Write(b)
	})
	f.s.Handle("GET /dl/1", func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "", timeZero, bytes.NewReader(sealed))
	})
	f.h = New(plugin.NewWeb("test"))
	f.h.API = f.s.URL + "/cs"
	return f
}

func TestParse(t *testing.T) {
	k32, k16 := enc64(make([]byte, 32)), enc64(make([]byte, 16))
	h := New(nil)
	for link, want := range map[string][2]bool{
		"https://mega.nz/file/FILEH001#" + k32:                        {true, false},
		"https://mega.nz/#!FILEH001!" + k32:                           {true, false},
		"https://mega.co.nz/#!FILEH001!" + k32:                        {true, false},
		"https://mega.nz/folder/FOLDH001#" + k16:                      {true, true},
		"https://mega.nz/#F!FOLDH001!" + k16:                          {true, true},
		"https://mega.nz/folder/FOLDH001#" + k16 + "/file/NODEH002":   {true, false},
		"https://mega.nz/folder/FOLDH001#" + k16 + "/folder/SUBH0001": {true, true},
		"https://mega.nz/file/FILEH001":                               {false, false}, // no key
		"https://mega.nz/file/FILEH001#" + k16:                        {false, false}, // folder-size key
		"https://example.com/file/FILEH001#" + k32:                    {false, false},
	} {
		u, _ := url.Parse(link)
		if h.Match(u) != want[0] || h.IsFolder(u) != want[1] {
			t.Errorf("%s: match %v folder %v, want %v", link, h.Match(u), h.IsFolder(u), want)
		}
	}
}

func TestResolveDecrypts(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	d, err := f.h.Resolve(ctx, "https://mega.nz/file/FILEH001#"+enc64(f.fileKey), "", nil)
	if err != nil || d.Filename != "film.mkv" || d.Size != int64(len(f.plain)) || d.Decrypt == nil {
		t.Fatalf("resolve = %+v, %v", d, err)
	}
	// Decrypting from an offset inside a block gives the right bytes.
	resp, err := http.Get(d.URL)
	if err != nil {
		t.Fatal(err)
	}
	sealed, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	for _, off := range []int64{0, 7, 16, 40_001} {
		got := append([]byte{}, sealed[off:]...)
		d.Decrypt(off).XORKeyStream(got, got)
		if !bytes.Equal(got, f.plain[off:]) {
			t.Errorf("decryption from %d differs", off)
		}
	}

	if _, err := f.h.Resolve(ctx, "https://mega.nz/file/FILEH001#"+enc64(random(t, 32)), "", nil); plugin.KindOf(err) != plugin.ErrPermanent {
		t.Errorf("wrong key: %v", err)
	}
	if info, err := f.h.Check(ctx, "https://mega.nz/file/GONEH001#"+enc64(f.fileKey)); err != nil || info.Online != plugin.Offline {
		t.Errorf("check dead = %+v, %v", info, err)
	}
}

func TestFolder(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	link := "https://mega.nz/folder/FOLDH001#" + enc64(f.folder)
	l, err := f.h.List(ctx, link, "", nil)
	if err != nil || l.Name != "Holidays" || len(l.Files) != 1 {
		t.Fatalf("list = %+v, %v", l, err)
	}
	e := l.Files[0]
	if e.Name != "inner.bin" || e.Size != int64(len(f.plain)) || e.URL != link+"/file/NODEH002" || e.Dir != "day 1" {
		t.Errorf("entry = %+v", e)
	}
	d, err := f.h.Resolve(ctx, e.URL, "", nil)
	if err != nil || d.Filename != "inner.bin" || d.Decrypt == nil {
		t.Fatalf("file in folder = %+v, %v", d, err)
	}
	if _, err := f.h.List(ctx, "https://mega.nz/folder/QUOTAH01#"+enc64(f.folder), "", nil); plugin.KindOf(err) != plugin.ErrWait {
		t.Errorf("quota: %v", err)
	}
	if _, err := f.h.List(ctx, "https://mega.nz/folder/GONEH001#"+enc64(f.folder), "", nil); plugin.KindOf(err) != plugin.ErrOffline {
		t.Errorf("missing folder: %v", fmt.Sprint(err))
	}
}

var timeZero = time.Time{}
