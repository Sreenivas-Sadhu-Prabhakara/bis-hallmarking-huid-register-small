package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func newTestServer(t *testing.T, path string) (*Server, *httptest.Server) {
	t.Helper()
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	s := NewServer(store, fstest.MapFS{"index.html": {Data: []byte("ok")}})
	s.now = func() time.Time { return time.Date(2026, 12, 29, 11, 0, 0, 0, time.Local) }
	ts := httptest.NewServer(s)
	t.Cleanup(ts.Close)
	return s, ts
}

func post(t *testing.T, ts *httptest.Server, body string) (int, map[string]any) {
	t.Helper()
	res, err := http.Post(ts.URL+"/api/entry", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func mustPost(t *testing.T, ts *httptest.Server, body string) float64 {
	t.Helper()
	code, out := post(t, ts, body)
	if code != 200 {
		t.Fatalf("%s -> %d %v", body, code, out)
	}
	return out["entry"].(map[string]any)["seq"].(float64)
}

const settingsBody = `{"kind":"settings","settings":{"shop":"S","district":"Pune","districtCovered":"yes","districtOrder":"S.O. 5997(E)",
 "turnover":"1,20,00,000","turnoverLimit":"40,00,000","weightLimit":"2","nineCarat":"unknown","feePerArticle":"75","feeMinimum":"200"}}`

func TestAPIJourneySurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "d.json")
	_, ts := newTestServer(t, path)
	mustPost(t, ts, settingsBody)
	mustPost(t, ts, `{"kind":"piece","piece":{"tag":"R-1","description":"ring","grade":"22K","gross":"4.500","net":"4.200","articleType":"none","origin":"unmarked"}}`)
	code, out := post(t, ts, `{"kind":"piece","piece":{"tag":"R-2","description":"ring","grade":"22K","gross":"4,5","net":"4","articleType":"none","origin":"unmarked"}}`)
	if code != 400 || !strings.Contains(out["error"].(string), `"4,5"`) {
		t.Fatalf("decimal comma: %d %v", code, out)
	}
	mustPost(t, ts, `{"kind":"lot","lot":{"ahc":"AHC One","sentOn":"2026-12-28","pieces":[2]}}`)
	mustPost(t, ts, `{"kind":"return","return":{"lot":3,"returnedOn":"","charged":"200","outcomes":[{"piece":2,"result":"hallmarked","huid":"hu 12 ab"}]}}`)
	mustPost(t, ts, `{"kind":"sale","sale":{"piece":2,"soldOn":"","bill":"INV-1","charge":"75"}}`)
	ts.Close()

	_, ts2 := newTestServer(t, path)
	res, _ := http.Get(ts2.URL + "/api/state")
	var st struct {
		State struct {
			Pieces []struct {
				Status, HUID string
				Sale         struct{ Disclosure string }
			}
		}
		Chain any
	}
	_ = json.NewDecoder(res.Body).Decode(&st)
	if len(st.State.Pieces) != 1 || st.State.Pieces[0].Status != "sold" || st.State.Pieces[0].HUID != "HU12AB" || st.Chain != nil {
		t.Fatalf("after restart: %+v", st)
	}
	if !strings.Contains(st.State.Pieces[0].Sale.Disclosure, "Net weight of gold: 4.200 g") {
		t.Fatal(st.State.Pieces[0].Sale.Disclosure)
	}
	res, _ = http.Get(ts2.URL + "/api/register.csv")
	body, _ := io.ReadAll(res.Body)
	if !strings.Contains(string(body), "HU12AB") || !strings.Contains(res.Header.Get("Content-Disposition"), "hallmarking-register.csv") {
		t.Fatal(string(body))
	}
}

func TestPlainFormPostRefused(t *testing.T) {
	_, ts := newTestServer(t, filepath.Join(t.TempDir(), "d.json"))
	res, _ := http.Post(ts.URL+"/api/entry", "text/plain", strings.NewReader(settingsBody))
	if res.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatal(res.StatusCode)
	}
}

func TestPhotoMustBeAnImage(t *testing.T) {
	_, ts := newTestServer(t, filepath.Join(t.TempDir(), "d.json"))
	res, _ := http.Post(ts.URL+"/api/photo", "image/jpeg", strings.NewReader("not a jpeg"))
	if res.StatusCode != 400 {
		t.Fatal(res.StatusCode)
	}
	res, _ = http.Post(ts.URL+"/api/photo", "image/jpeg", strings.NewReader("\xFF\xD8\xFF\xE0fakejpeg"))
	var out map[string]string
	_ = json.NewDecoder(res.Body).Decode(&out)
	if len(out["sha"]) != 64 {
		t.Fatal(out)
	}
	code, _ := post(t, ts, `{"kind":"piece","piece":{"tag":"P","description":"x","grade":"18K","gross":"3","net":"3","articleType":"none","origin":"unmarked","photoSha":"`+out["sha"]+`"}}`)
	if code != 200 {
		t.Fatal(code)
	}
	code, _ = post(t, ts, `{"kind":"piece","piece":{"tag":"Q","description":"x","grade":"18K","gross":"3","net":"3","articleType":"none","origin":"unmarked","photoSha":"abc"}}`)
	if code != 400 {
		t.Fatal("a piece pointing at a missing photo was accepted")
	}
}

func TestTamperedFileOpensLoudAndRefusesWrites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "d.json")
	_, ts := newTestServer(t, path)
	mustPost(t, ts, `{"kind":"piece","piece":{"tag":"T","description":"chain","grade":"22K","gross":"10","net":"10","articleType":"none","origin":"unmarked"}}`)
	ts.Close()
	raw, _ := os.ReadFile(path)
	os.WriteFile(path, []byte(strings.Replace(string(raw), `"grossMg": 10000`, `"grossMg": 9000`, 1)), 0o600)
	_, ts2 := newTestServer(t, path)
	res, _ := http.Get(ts2.URL + "/api/state")
	var st struct{ Chain *struct{ Seq int } }
	_ = json.NewDecoder(res.Body).Decode(&st)
	if st.Chain == nil || st.Chain.Seq != 1 {
		t.Fatalf("tamper not reported: %+v", st)
	}
	if code, out := post(t, ts2, settingsBody); code != 409 || !strings.Contains(out["error"].(string), "broken") {
		t.Fatalf("wrote onto a broken chain: %d %v", code, out)
	}
}

func TestDamagedFileRefused(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{"empty.json": "", "cut.json": `{"entries":[{"format":"huid-entry-v1"`, "other.json": `{"x":1}`} {
		p := filepath.Join(dir, name)
		os.WriteFile(p, []byte(body), 0o600)
		if _, err := OpenStore(p); err == nil {
			t.Errorf("%s opened as a register", name)
		}
	}
}

func TestFailedSaveLeavesMemoryAlone(t *testing.T) {
	dir := t.TempDir()
	store, err := OpenStore(filepath.Join(dir, "sub", "d.json"))
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "sub"), []byte("a file where the folder should be"), 0o600)
	s := NewServer(store, fstest.MapFS{})
	ts := httptest.NewServer(s)
	defer ts.Close()
	if code, _ := post(t, ts, settingsBody); code == 200 {
		t.Fatal("save should have failed")
	}
	if len(store.book.Entries) != 0 {
		t.Fatal("memory changed although the file was not saved")
	}
}

func TestVerifyRereadsTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "d.json")
	_, ts := newTestServer(t, path)
	mustPost(t, ts, `{"kind":"piece","piece":{"tag":"T","description":"chain","grade":"22K","gross":"10","net":"10","articleType":"none","origin":"unmarked"}}`)
	check := func() map[string]any {
		res, _ := http.Get(ts.URL + "/api/verify")
		var out map[string]any
		_ = json.NewDecoder(res.Body).Decode(&out)
		return out
	}
	if out := check(); out["break"] != nil {
		t.Fatalf("intact file reported broken: %v", out)
	}
	raw, _ := os.ReadFile(path)
	os.WriteFile(path, []byte(strings.Replace(string(raw), `"chain"`, `"chainX"`, 1)), 0o600)
	if out := check(); out["break"] == nil {
		t.Fatal("a file edited while running was not caught")
	}
}

func TestPreviewGivesNoBillTextForAPieceThatMayNotBeSold(t *testing.T) {
	_, ts := newTestServer(t, filepath.Join(t.TempDir(), "d.json"))
	mustPost(t, ts, settingsBody)
	id := mustPost(t, ts, `{"kind":"piece","piece":{"tag":"N","description":"necklace","grade":"22K","gross":"20","net":"19","articleType":"none","origin":"unmarked"}}`)
	res, _ := http.Get(ts.URL + "/api/sale-preview?piece=" + fmtInt(id))
	var out struct {
		Verdict    struct{ Code string }
		Disclosure string
	}
	_ = json.NewDecoder(res.Body).Decode(&out)
	if out.Verdict.Code != "needs-hallmark" || out.Disclosure != "" {
		t.Fatalf("%+v", out)
	}
}

func fmtInt(f float64) string { return strconv.Itoa(int(f)) }
