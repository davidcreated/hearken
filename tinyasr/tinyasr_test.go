package tinyasr

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

type tinyasrSpec struct {
	Events []struct {
		JSON   string            `json:"json"`
		Expect []json.RawMessage `json:"expect"`
	} `json:"events"`
	Malformed   []string `json:"malformed"`
	Transcripts []struct {
		Name  string `json:"name"`
		Steps []struct {
			Heard  float64  `json:"heard"`
			Add    []string `json:"add"`
			Expect *struct {
				Text  *string `json:"text"`
				Final *string `json:"final"`
				Ended *bool   `json:"ended"`
			} `json:"expect"`
		} `json:"steps"`
	} `json:"transcripts"`
}

func readTinyasrSpec(t *testing.T) tinyasrSpec {
	t.Helper()
	raw, err := os.ReadFile("../spec/tinyasr.json")
	if err != nil {
		t.Fatal(err)
	}
	var spec tinyasrSpec
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatalf("spec/tinyasr.json: %v", err)
	}
	if len(spec.Events) == 0 || len(spec.Malformed) == 0 || len(spec.Transcripts) == 0 {
		t.Fatal("spec/tinyasr.json is missing a section")
	}
	return spec
}

func shapeOf(e Event) map[string]any {
	switch e := e.(type) {
	case Commit:
		return map[string]any{"type": "commit", "words": e.Words}
	case Replace:
		return map[string]any{"type": "replace", "words": e.Words}
	case Partial:
		return map[string]any{"type": "partial", "open": e.Open, "tail": e.Tail}
	case EndOfTurn:
		return map[string]any{"type": "eou", "at": e.At, "p": e.Probability}
	}
	return nil
}

func canonical(t *testing.T, raw []byte) string {
	t.Helper()
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	out, _ := json.Marshal(v)
	return string(out)
}

func TestParseEvents(t *testing.T) {
	spec := readTinyasrSpec(t)
	for _, c := range spec.Events {
		events, err := ParseEvents([]byte(c.JSON))
		if err != nil {
			t.Errorf("ParseEvents(%s): %v", c.JSON, err)
			continue
		}
		if len(events) != len(c.Expect) {
			t.Errorf("ParseEvents(%s) = %d events, want %d", c.JSON, len(events), len(c.Expect))
			continue
		}
		for i, e := range events {
			got, _ := json.Marshal(shapeOf(e))
			if canonical(t, got) != canonical(t, c.Expect[i]) {
				t.Errorf("event %d of %s = %s, want %s", i, c.JSON, got, c.Expect[i])
			}
		}
	}
	for _, bad := range spec.Malformed {
		if events, err := ParseEvents([]byte(bad)); err == nil {
			t.Errorf("ParseEvents(%s) = %v, want an error", bad, events)
		}
	}
}

func shorthandWords(text string) []Word {
	var out []Word
	for _, w := range strings.Fields(text) {
		join := strings.HasPrefix(w, "+")
		out = append(out, Word{Text: strings.TrimPrefix(w, "+"), Join: join})
	}
	return out
}

func shorthandEvent(t *testing.T, text string) Event {
	t.Helper()
	kind, rest, _ := strings.Cut(text, " ")
	switch kind {
	case "commit":
		return Commit{Words: shorthandWords(rest)}
	case "replace":
		return Replace{Words: shorthandWords(rest)}
	case "partial":
		open, tail, _ := strings.Cut(rest, "|")
		return Partial{Open: shorthandWords(open), Tail: shorthandWords(tail)}
	case "eou":
		fields := strings.Fields(rest)
		at, _ := strconv.ParseFloat(fields[0], 64)
		p, _ := strconv.ParseFloat(fields[1], 64)
		return EndOfTurn{At: at, Probability: p}
	}
	t.Fatalf("unknown event %q", text)
	return nil
}

func TestTranscripts(t *testing.T) {
	for _, c := range readTinyasrSpec(t).Transcripts {
		t.Run(c.Name, func(t *testing.T) {
			var transcript Transcript
			for i, step := range c.Steps {
				if step.Heard > 0 {
					transcript.Heard(step.Heard)
				}
				for _, e := range step.Add {
					transcript.Add(shorthandEvent(t, e))
				}
				want := step.Expect
				if want == nil {
					continue
				}
				if want.Text != nil && transcript.Text() != *want.Text {
					t.Errorf("step %d: text %q, want %q", i+1, transcript.Text(), *want.Text)
				}
				if want.Final != nil && transcript.FinalText() != *want.Final {
					t.Errorf("step %d: final %q, want %q", i+1, transcript.FinalText(), *want.Final)
				}
				if want.Ended != nil && transcript.Ended() != *want.Ended {
					t.Errorf("step %d: ended %v, want %v", i+1, transcript.Ended(), *want.Ended)
				}
			}
		})
	}
}

func TestContextPutsNamesInTheTitle(t *testing.T) {
	c := Context{
		Names:   []string{"Flex", " kitchen lights ", "", "Flex"},
		Modes:   []string{"Away"},
		Phrases: []string{"good night"},
	}
	if c.Title() != "Flex, kitchen lights" || c.Caption() != "Away" || c.Description() != "good night" {
		t.Fatalf("title %q, caption %q, description %q", c.Title(), c.Caption(), c.Description())
	}
}

func gzipped(t *testing.T, body []byte) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := gzip.NewWriter(&b)
	zw.Write(body)
	zw.Close()
	return b.Bytes()
}

func sum(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func TestFetchResumesChecksAndUnpacks(t *testing.T) {
	model := bytes.Repeat([]byte("tinyasr model "), 1000)
	gz := gzipped(t, model)
	file := ModelFile{Name: "test.tzf", GzipSHA256: sum(gz), SHA256: sum(model), Size: int64(len(model))}
	var ranges []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ranges = append(ranges, r.Header.Get("Range"))
		http.ServeContent(w, r, "test.tzf.gz", time.Time{}, bytes.NewReader(gz))
	}))
	defer server.Close()
	dir := t.TempDir()
	half := filepath.Join(dir, "test.tzf.gz.part")
	if err := os.WriteFile(half, gz[:len(gz)/2], 0o644); err != nil {
		t.Fatal(err)
	}
	fetcher := Fetcher{BaseURL: server.URL}
	if err := fetcher.Fetch(context.Background(), dir, file); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "test.tzf"))
	if err != nil || !bytes.Equal(got, model) {
		t.Fatalf("unpacked model wrong: %v", err)
	}
	if len(ranges) != 1 || ranges[0] != "bytes="+strconv.Itoa(len(gz)/2)+"-" {
		t.Fatalf("ranges %q, want one resumed request", ranges)
	}
	if _, err := os.Stat(half); !os.IsNotExist(err) {
		t.Fatal("the .gz.part file was left behind")
	}
	if err := fetcher.Fetch(context.Background(), dir, file); err != nil || len(ranges) != 1 {
		t.Fatalf("a verified model was downloaded again: %v, %d requests", err, len(ranges))
	}
}

func TestFetchRejectsATamperedDownload(t *testing.T) {
	model := []byte("the real model")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(gzipped(t, []byte("something else")))
	}))
	defer server.Close()
	dir := t.TempDir()
	file := ModelFile{Name: "test.tzf", GzipSHA256: sum(gzipped(t, model)), SHA256: sum(model), Size: int64(len(model))}
	if err := (Fetcher{BaseURL: server.URL}).Fetch(context.Background(), dir, file); err == nil {
		t.Fatal("want a checksum error")
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Fatalf("left %d files behind", len(entries))
	}
}

func wav(channels, rate, bits int, samples ...int16) []byte {
	var data bytes.Buffer
	for _, s := range samples {
		binary.Write(&data, binary.LittleEndian, s)
	}
	var b bytes.Buffer
	b.WriteString("RIFF")
	binary.Write(&b, binary.LittleEndian, uint32(4+8+16+8+3+1+8+data.Len()))
	b.WriteString("WAVE")
	b.WriteString("fmt ")
	binary.Write(&b, binary.LittleEndian, uint32(16))
	binary.Write(&b, binary.LittleEndian, uint16(1))
	binary.Write(&b, binary.LittleEndian, uint16(channels))
	binary.Write(&b, binary.LittleEndian, uint32(rate))
	binary.Write(&b, binary.LittleEndian, uint32(rate*channels*bits/8))
	binary.Write(&b, binary.LittleEndian, uint16(channels*bits/8))
	binary.Write(&b, binary.LittleEndian, uint16(bits))
	b.WriteString("LIST")
	binary.Write(&b, binary.LittleEndian, uint32(3))
	b.WriteString("abc\x00")
	b.WriteString("data")
	binary.Write(&b, binary.LittleEndian, uint32(data.Len()))
	b.Write(data.Bytes())
	return b.Bytes()
}

func TestReadWAV(t *testing.T) {
	samples, err := ReadWAV(bytes.NewReader(wav(1, 16000, 16, 0, 16384, -32768)))
	if err != nil {
		t.Fatal(err)
	}
	if len(samples) != 3 || samples[0] != 0 || samples[1] != 0.5 || samples[2] != -1 {
		t.Fatalf("samples %v", samples)
	}
	for _, bad := range [][]byte{wav(2, 16000, 16), wav(1, 44100, 16), []byte("not a wav file")} {
		if _, err := ReadWAV(bytes.NewReader(bad)); err == nil {
			t.Error("want an error for a file that isn't 16 kHz mono PCM16")
		}
	}
}
