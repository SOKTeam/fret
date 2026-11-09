package googledrive

import (
	"context"
	"net/url"
	"testing"

	"github.com/laidwin/fret/internal/plugin"
	"github.com/laidwin/fret/internal/plugin/plugintest"
)

const warningPage = `<!DOCTYPE html><html><head><title>Google Drive - Virus scan warning</title></head><body>
<div id="uc-text"><p class="uc-warning-subcaption"><span class="uc-name-size"><a href="/open?id=BIGFILE0123456">fcn8s_from_caffe.npz</a> (476M)</span> is too large for Google to scan for viruses.</p>
<form id="download-form" action="{{base}}/download" method="get"><input type="submit" id="uc-download-link" value="Download anyway"/><input type="hidden" name="id" value="BIGFILE0123456"><input type="hidden" name="export" value="download"><input type="hidden" name="confirm" value="t"><input type="hidden" name="uuid" value="4cbc44e5-b2da"></form></div></body></html>`

const folderPage = `<!DOCTYPE html><html><head><title>gdown &amp; co</title></head><body>
<div class="flip-entry" id="entry-SUBFOLDER0123" tabindex="0" role="link"><div class="flip-entry-info"><a href="https://drive.google.com/drive/folders/SUBFOLDER0123" target="_blank"><div class="flip-entry-title">deep_folder</div></a></div></div>
<div class="flip-entry" id="entry-NATIVEDOC0123" tabindex="0" role="link"><div class="flip-entry-info"><a href="https://docs.google.com/document/d/NATIVEDOC0123/edit?usp=drive_web" target="_blank"><div class="flip-entry-title">notes</div></a></div></div>
<div class="flip-entry" id="entry-SMALLFILE0123" tabindex="0" role="link"><div class="flip-entry-info"><a href="https://drive.google.com/file/d/SMALLFILE0123/view?usp=drive_web" target="_blank"><div class="flip-entry-title">spam.txt</div></a></div></div>
</body></html>`

func fake(t *testing.T) (*Hoster, *plugintest.Server) {
	t.Helper()
	s := plugintest.New(t)
	s.Reply("GET /download?export=download&id=SMALLFILE0123", plugintest.Reply{
		Body:   "spam\n",
		Header: map[string]string{"Content-Type": "application/octet-stream", "Content-Disposition": `attachment; filename="spam.txt"`},
	})
	s.Reply("GET /download?export=download&id=BIGFILE0123456", plugintest.Reply{Body: warningPage, Header: map[string]string{"Content-Type": "text/html; charset=utf-8"}})
	s.Reply("GET /download?export=download&id=QUOTAFILE0123", plugintest.Reply{Body: "<p>Too many users have viewed or downloaded this file recently.</p>", Header: map[string]string{"Content-Type": "text/html"}})
	s.Reply("GET /embeddedfolderview?id=FOLDER0123456", plugintest.Reply{Body: folderPage, Header: map[string]string{"Content-Type": "text/html"}})
	h := New(plugin.NewWeb("test"))
	h.Download, h.Site = s.URL+"/download", s.URL
	return h, s
}

func TestMatch(t *testing.T) {
	h := New(nil)
	for link, want := range map[string][2]bool{
		"https://drive.google.com/file/d/1l_5RK28JRL19wpT22B-DY9We3TVXnnQQ/view?usp=sharing": {true, false},
		"https://drive.google.com/uc?id=0B9P1L--7Wd2vU3VUVlFnbTgtS2c&export=download":        {true, false},
		"https://drive.google.com/open?id=0B9P1L--7Wd2vU3VUVlFnbTgtS2c":                      {true, false},
		"https://docs.google.com/uc?id=0B9P1L--7Wd2vU3VUVlFnbTgtS2c":                         {true, false},
		"https://drive.usercontent.google.com/download?id=0B9P1L--7Wd2vU3VUVlFnbTgtS2c":      {true, false},
		"https://drive.google.com/drive/folders/15uNXeRBIhVvZJIhL4yTw4IsStMhUaaxl":           {true, true},
		"https://drive.google.com/drive/u/0/folders/15uNXeRBIhVvZJIhL4yTw4IsStMhUaaxl":       {true, true},
		"https://drive.google.com/folderview?id=15uNXeRBIhVvZJIhL4yTw4IsStMhUaaxl":           {true, true},
		"https://docs.google.com/document/d/1TFYNzuZJTgNGzGmjraZ58ZVOh9_YoKeBnU/edit":        {false, false},
		"https://drive.google.com/":                                    {false, false},
		"https://example.com/file/d/1l_5RK28JRL19wpT22B-DY9We3TVXnnQQ": {false, false},
	} {
		u, _ := url.Parse(link)
		if h.Match(u) != want[0] || h.IsFolder(u) != want[1] {
			t.Errorf("%s: match %v folder %v, want %v", link, h.Match(u), h.IsFolder(u), want)
		}
	}
}

func TestResolve(t *testing.T) {
	h, s := fake(t)
	ctx := context.Background()

	d, err := h.Resolve(ctx, "https://drive.google.com/file/d/SMALLFILE0123/view", "", nil)
	if err != nil || d.URL != s.URL+"/download?export=download&id=SMALLFILE0123" || d.Filename != "spam.txt" {
		t.Fatalf("small file = %+v, %v", d, err)
	}
	d, err = h.Resolve(ctx, "https://drive.google.com/uc?id=BIGFILE0123456", "", nil)
	want := s.URL + "/download?confirm=t&export=download&id=BIGFILE0123456&uuid=4cbc44e5-b2da"
	if err != nil || d.URL != want || d.Filename != "fcn8s_from_caffe.npz" {
		t.Fatalf("large file = %+v, %v", d, err)
	}
	info, err := h.Check(ctx, "https://drive.google.com/uc?id=BIGFILE0123456")
	if err != nil || info.Size != 476<<20 || info.Online != plugin.Online {
		t.Errorf("check large = %+v, %v", info, err)
	}
	if _, err := h.Resolve(ctx, "https://drive.google.com/file/d/QUOTAFILE0123/view", "", nil); plugin.KindOf(err) != plugin.ErrWait {
		t.Errorf("quota: %v", err)
	}
	if _, err := h.Resolve(ctx, "https://drive.google.com/file/d/MISSINGFILE01/view", "", nil); plugin.KindOf(err) != plugin.ErrOffline {
		t.Errorf("missing: %v", err)
	}
}

func TestList(t *testing.T) {
	h, s := fake(t)
	l, err := h.List(context.Background(), "https://drive.google.com/drive/folders/FOLDER0123456?usp=sharing", "", nil)
	if err != nil || l.Name != "gdown & co" || len(l.Files) != 2 {
		t.Fatalf("list = %+v, %v", l, err)
	}
	if l.Files[0].URL != s.URL+"/drive/folders/SUBFOLDER0123" || l.Files[1].URL != s.URL+"/file/d/SMALLFILE0123/view" || l.Files[1].Name != "spam.txt" ||
		!l.Files[0].Folder || l.Files[1].Folder {
		t.Errorf("entries = %+v", l.Files)
	}
	if _, err := h.List(context.Background(), "https://drive.google.com/drive/folders/GONEFOLDER0123", "", nil); plugin.KindOf(err) != plugin.ErrOffline {
		t.Errorf("missing folder: %v", err)
	}
}
