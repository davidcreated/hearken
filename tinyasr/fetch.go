package tinyasr

import (
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
)

// Fetcher downloads pinned model files and checks them.
type Fetcher struct {
	// BaseURL defaults to ModelsURL.
	BaseURL string
	// Client defaults to http.DefaultClient.
	Client *http.Client
}

// FetchModels downloads every pinned model into dir.
func FetchModels(ctx context.Context, dir string) error {
	return Fetcher{}.Fetch(ctx, dir, ModelFiles...)
}

// Fetch puts each file, unpacked, in dir. A file already there with the
// right checksum is left alone. A download that stops part way resumes on
// the next run. Nothing lands under its real name until both checksums
// match, so a bad download never looks like a good model.
func (f Fetcher) Fetch(ctx context.Context, dir string, files ...ModelFile) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, file := range files {
		if err := f.fetch(ctx, dir, file); err != nil {
			return fmt.Errorf("%s: %w", file.Name, err)
		}
	}
	return nil
}

func (f Fetcher) fetch(ctx context.Context, dir string, file ModelFile) error {
	path := filepath.Join(dir, file.Name)
	if sum, err := sha256File(path); err == nil && sum == file.SHA256 {
		return nil
	}
	gz := path + ".gz.part"
	if sum, err := sha256File(gz); err != nil || sum != file.GzipSHA256 {
		if err := f.download(ctx, file.Name+".gz", gz); err != nil {
			return err
		}
		if sum, err := sha256File(gz); err != nil || sum != file.GzipSHA256 {
			os.Remove(gz)
			return errors.New("the download doesn't match its SHA-256 and was removed")
		}
	}
	if err := unpack(gz, path+".part", file); err != nil {
		os.Remove(path + ".part")
		return err
	}
	if err := os.Rename(path+".part", path); err != nil {
		return err
	}
	return os.Remove(gz)
}

func (f Fetcher) download(ctx context.Context, name, to string) error {
	base, client := f.BaseURL, f.Client
	if base == "" {
		base = ModelsURL
	}
	if client == nil {
		client = http.DefaultClient
	}
	out, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer out.Close()
	have, err := out.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/"+name, nil)
	if err != nil {
		return err
	}
	if have > 0 {
		req.Header.Set("Range", "bytes="+strconv.FormatInt(have, 10)+"-")
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusPartialContent && have > 0:
	case resp.StatusCode == http.StatusRequestedRangeNotSatisfiable && have > 0:
		return nil
	case resp.StatusCode == http.StatusOK:
		if err := out.Truncate(0); err != nil {
			return err
		}
		if _, err := out.Seek(0, io.SeekStart); err != nil {
			return err
		}
	default:
		return fmt.Errorf("GET %s: %s", req.URL, resp.Status)
	}
	if _, err := io.Copy(out, resp.Body); err != nil {
		return err
	}
	return out.Close()
}

func unpack(gzPath, to string, file ModelFile) error {
	in, err := os.Open(gzPath)
	if err != nil {
		return err
	}
	defer in.Close()
	zr, err := gzip.NewReader(in)
	if err != nil {
		return err
	}
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	defer out.Close()
	sum := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, sum), zr)
	if err != nil {
		return err
	}
	if n != file.Size || hex.EncodeToString(sum.Sum(nil)) != file.SHA256 {
		return errors.New("the unpacked model doesn't match its pinned size and SHA-256")
	}
	return out.Close()
}

func sha256File(path string) (string, error) {
	in, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer in.Close()
	sum := sha256.New()
	if _, err := io.Copy(sum, in); err != nil {
		return "", err
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}
