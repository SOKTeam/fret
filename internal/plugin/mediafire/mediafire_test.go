package mediafire

import (
	"context"
	"net/http"
	"net/url"
	"testing"

	"github.com/laidwin/fret/internal/plugin"
	"github.com/laidwin/fret/internal/plugin/plugintest"
)

func fake(t *testing.T) (*Hoster, *plugintest.Server) {
	t.Helper()
	s := plugintest.New(t)
	s.Handle("GET /api/1.5/file/get_info.php", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("quick_key") {
		case "abcdefgh123":
			_, _ = w.Write([]byte(`{"response":{"file_info":{"quickkey":"abcdefgh123","filename":"setup.zip","size":"20480"},"result":"Success"}}`))
		case "locked12345":
			_, _ = w.Write([]byte(`{"response":{"file_info":{"quickkey":"locked12345","filename":"secret.rar","size":"10","password_protected":"yes"},"result":"Success"}}`))
		default:
			_, _ = w.Write([]byte(`{"response":{"action":"file\/get_info","message":"Unknown or Invalid QuickKey","error":110,"result":"Error"}}`))
		}
	})
	s.Reply("GET /file/abcdefgh123", plugintest.Reply{Body: `<a class="input popsok" aria-label="Download file" href="https://download1234.mediafire.com/xyz/abcdefgh123/setup.zip" id="downloadButton">Download (20KB)</a>`})
	s.Handle("GET /file/locked12345", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<form name="form_password" method="post"><input type="password" name="downloadp"></form>`))
	})
	s.Handle("POST /file/locked12345", func(w http.ResponseWriter, r *http.Request) {
		if r.PostForm.Get("downloadp") != "sesame" {
			_, _ = w.Write([]byte(`<form name="form_password" method="post"></form>`))
			return
		}
		// The scrambled form of the button: base64 of the link.
		_, _ = w.Write([]byte(`<a aria-label="Download file" href="javascript:void(0)" data-scrambled-url="aHR0cHM6Ly9kb3dubG9hZDEubWVkaWFmaXJlLmNvbS9zZWNyZXQucmFy">Download</a>`))
	})
	s.Handle("GET /api/1.5/folder/get_info.php", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"response":{"folder_info":{"folderkey":"folder12345","name":"Mods"},"result":"Success"}}`))
	})
	s.Handle("GET /api/1.5/folder/get_content.php", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case q.Get("content_type") == "files" && q.Get("chunk") == "1":
			_, _ = w.Write([]byte(`{"response":{"folder_content":{"files":[{"quickkey":"aaaaaaaa1","filename":"a.zip","size":"1"}],"more_chunks":"yes"},"result":"Success"}}`))
		case q.Get("content_type") == "files":
			_, _ = w.Write([]byte(`{"response":{"folder_content":{"files":[{"quickkey":"bbbbbbbb2","filename":"b.zip","size":"2"}],"more_chunks":"no"},"result":"Success"}}`))
		default:
			_, _ = w.Write([]byte(`{"response":{"folder_content":{"folders":[{"folderkey":"subfolder1","name":"Extras"}],"more_chunks":"no"},"result":"Success"}}`))
		}
	})
	h := New(plugin.NewWeb("test"))
	h.Base = s.URL
	return h, s
}

func TestMatch(t *testing.T) {
	h := New(nil)
	for link, want := range map[string][2]bool{
		"https://www.mediafire.com/file/abcdefgh123/setup.zip/file": {true, false},
		"https://mediafire.com/file/abcdefgh123":                    {true, false},
		"https://www.mediafire.com/view/abcdefgh123/x.pdf/file":     {true, false},
		"http://www.mediafire.com/?abcdefgh123":                     {true, false},
		"https://www.mediafire.com/folder/folder12345/Mods":         {true, true},
		"https://www.mediafire.com/":                                {false, false},
		"https://example.com/file/abcdefgh123":                      {false, false},
	} {
		u, _ := url.Parse(link)
		if h.Match(u) != want[0] || h.IsFolder(u) != want[1] {
			t.Errorf("%s: match %v folder %v, want %v", link, h.Match(u), h.IsFolder(u), want)
		}
	}
}

func TestResolve(t *testing.T) {
	h, _ := fake(t)
	ctx := context.Background()
	d, err := h.Resolve(ctx, "https://www.mediafire.com/file/abcdefgh123/setup.zip/file", "", nil)
	if err != nil || d.URL != "https://download1234.mediafire.com/xyz/abcdefgh123/setup.zip" || d.Filename != "setup.zip" || d.Size != 20480 {
		t.Fatalf("resolve = %+v, %v", d, err)
	}
	if _, err := h.Resolve(ctx, "https://www.mediafire.com/file/locked12345", "", nil); plugin.KindOf(err) != plugin.ErrPassword {
		t.Errorf("no password: %v", err)
	}
	if _, err := h.Resolve(ctx, "https://www.mediafire.com/file/locked12345", "wrong", nil); plugin.KindOf(err) != plugin.ErrPassword {
		t.Errorf("wrong password: %v", err)
	}
	d, err = h.Resolve(ctx, "https://www.mediafire.com/file/locked12345", "sesame", nil)
	if err != nil || d.URL != "https://download1.mediafire.com/secret.rar" {
		t.Errorf("password = %+v, %v", d, err)
	}
	if info, err := h.Check(ctx, "https://www.mediafire.com/file/missing0000"); err != nil || info.Online != plugin.Offline {
		t.Errorf("check missing = %+v, %v", info, err)
	}
}

func TestList(t *testing.T) {
	h, s := fake(t)
	l, err := h.List(context.Background(), "https://www.mediafire.com/folder/folder12345/Mods", "", nil)
	if err != nil || l.Name != "Mods" || len(l.Files) != 3 {
		t.Fatalf("list = %+v, %v", l, err)
	}
	if l.Files[1].URL != s.URL+"/file/bbbbbbbb2" || l.Files[2].URL != s.URL+"/folder/subfolder1" ||
		l.Files[1].Folder || !l.Files[2].Folder || l.Files[2].Name != "Extras" {
		t.Errorf("entries = %+v", l.Files)
	}
}
