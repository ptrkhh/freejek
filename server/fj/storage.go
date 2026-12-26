package fj

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/ptrkhh/freejek/server/store"
)

// Files live in Supabase Storage: drivers' photos and QRIS in the public "photos" bucket (riders see them on a
// trip), their documents in the private "docs" bucket (staff open them at /tim, through links that expire).

// storage calls Supabase Storage and reads the answer into out, unless that is nil.
func (f *fj) storage(method, path, contentType string, body io.Reader, out any) error {
	req, err := http.NewRequest(method, f.cfg.SupabaseURL+"/storage/v1/object/"+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("apikey", f.cfg.SecretKey)
	req.Header.Set("Authorization", "Bearer "+f.cfg.SecretKey)
	req.Header.Set("Content-Type", contentType)
	res, err := f.files.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(res.Body, 300))
		return fmt.Errorf("storage %s %s: %s %s", method, path, res.Status, msg)
	}
	if out != nil {
		return json.NewDecoder(res.Body).Decode(out)
	}
	return nil
}

func (f *fj) upload(bucket, path, contentType string, body io.Reader) error {
	return f.storage(http.MethodPost, bucket+"/"+path, contentType, body, nil)
}

// signedURL is an address that opens a private file until it expires.
func (f *fj) signedURL(bucket, path string, valid time.Duration) (string, error) {
	b, _ := json.Marshal(map[string]int{"expiresIn": int(valid.Seconds())})
	var out struct {
		SignedURL string `json:"signedURL"`
	}
	err := f.storage(http.MethodPost, "sign/"+bucket+"/"+path, "application/json", bytes.NewReader(b), &out)
	return f.cfg.SupabaseURL + "/storage/v1" + out.SignedURL, err
}

func (f *fj) removeFiles(bucket string, paths ...string) error {
	if len(paths) == 0 {
		return nil
	}
	b, _ := json.Marshal(map[string][]string{"prefixes": paths})
	return f.storage(http.MethodDelete, bucket, "application/json", bytes.NewReader(b), nil)
}

// driverFile is the address of a driver's photo or QRIS, which trips and favorites keep a copy of.
func (f *fj) driverFile(d *store.Record, field string) string {
	if path := d.GetString(field); path != "" {
		return f.cfg.SupabaseURL + "/storage/v1/object/public/photos/" + path
	}
	return ""
}
