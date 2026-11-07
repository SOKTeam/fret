package clicknload

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/hex"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/laidwin/fret/internal/queue"
	"github.com/laidwin/fret/internal/store"
)

// encrypt produit des données « addcrypted2 » comme le ferait un site.
func encrypt(t *testing.T, keyHex string, links string) string {
	t.Helper()
	key, _ := hex.DecodeString(keyHex)
	plain := []byte(links)
	if pad := len(plain) % aes.BlockSize; pad != 0 {
		plain = append(plain, make([]byte, aes.BlockSize-pad)...)
	}
	block, _ := aes.NewCipher(key)
	out := make([]byte, len(plain))
	cipher.NewCBCEncrypter(block, key).CryptBlocks(out, plain)
	return base64.StdEncoding.EncodeToString(out)
}

func TestDecrypt(t *testing.T) {
	const key = "31323334353637383930393837363534"
	crypted := encrypt(t, key, "https://1fichier.com/?aaaa\r\nhttps://1fichier.com/?bbbb\r\n")
	jk := "function f(){ return '" + key + "';}"
	links, err := Decrypt(jk, crypted)
	if err != nil || len(links) != 2 || links[1] != "https://1fichier.com/?bbbb" {
		t.Fatalf("Decrypt = %v, %v", links, err)
	}
	// Certains sites envoient le base64 dans un formulaire : les « + » deviennent des espaces.
	if _, err := Decrypt(jk, strings.ReplaceAll(crypted, "+", " ")); err != nil {
		t.Errorf("base64 avec espaces : %v", err)
	}
	for _, bad := range [][2]string{{"function f(){return 1;}", crypted}, {jk, "pas du base64 !"}, {jk, "YWJj"}} {
		if _, err := Decrypt(bad[0], bad[1]); err == nil {
			t.Errorf("Decrypt(%q, %q) aurait dû échouer", bad[0], bad[1])
		}
	}
}

type fakeQueue struct{ got []queue.NewPackage }

func (f *fakeQueue) AddPackage(_ context.Context, in queue.NewPackage) (queue.PackageView, error) {
	f.got = append(f.got, in)
	links, _ := queue.ParseLinks(in.Links)
	if len(links) == 0 {
		return queue.PackageView{}, &queue.InputError{Msg: "aucun lien"}
	}
	return queue.PackageView{ID: 1, Name: in.Name}, nil
}

func newServer(t *testing.T) (*Server, *fakeQueue, *httptest.Server) {
	t.Helper()
	st, err := store.OpenMemory(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	fq := &fakeQueue{}
	s, err := New(context.Background(), st, fq, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)
	return s, fq, srv
}

func post(t *testing.T, u string, form url.Values) (int, string) {
	t.Helper()
	resp, err := http.PostForm(u, form)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func TestCollectFlow(t *testing.T) {
	s, fq, srv := newServer(t)

	resp, err := http.Get(srv.URL + "/jdcheck.js")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(b), "jdownloader=true") {
		t.Errorf("jdcheck = %q", b)
	}

	code, body := post(t, srv.URL+"/flash/add", url.Values{
		"urls": {"https://exemple.fr/a.zip\nhttps://exemple.fr/b.zip"}, "source": {"https://www.site.example/page"},
		"passwords": {"motdepasse\nautre"},
	})
	if code != 200 || body != "success\r\n" {
		t.Fatalf("flash/add = %d %q", code, body)
	}
	got := fq.got[0]
	if got.Name != "Collecte depuis site.example" || got.Password != "motdepasse" || !got.Hold || got.Source != "collecte" {
		t.Errorf("envoi collecté = %+v", got)
	}

	const key = "000102030405060708090a0b0c0d0e0f"
	code, _ = post(t, srv.URL+"/flash/addcrypted2", url.Values{
		"jk":      {"function f(){ return '" + key + "';}"},
		"crypted": {encrypt(t, key, "https://exemple.fr/c.rar")},
		"package": {"Mon envoi"},
	})
	if code != 200 || fq.got[1].Name != "Mon envoi" || fq.got[1].Links[0] != "https://exemple.fr/c.rar" {
		t.Errorf("addcrypted2 = %d %+v", code, fq.got[1])
	}

	if code, _ := post(t, srv.URL+"/flash/add", url.Values{"urls": {"rien"}}); code != 400 {
		t.Errorf("liens invalides = %d", code)
	}

	// Collecte coupée : invisible pour les sites.
	if _, err := s.UpdateSettings(context.Background(), Settings{Enabled: false}); err != nil {
		t.Fatal(err)
	}
	resp, err = http.Get(srv.URL + "/jdcheck.js")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 404 {
		t.Errorf("collecte désactivée : jdcheck = %d", resp.StatusCode)
	}
}
