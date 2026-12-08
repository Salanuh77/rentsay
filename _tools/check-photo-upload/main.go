// Check the deployed Caddy -> S3 signature path without adding public records.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"time"

	"github.com/Salanuh77/landlord-atlas/internal/privateobjects"
	"github.com/minio/minio-go/v7"
)

func check() (err error) {
	bucket := privateobjects.Configured()
	origin, err := url.Parse(os.Getenv("PUBLIC_ORIGIN"))
	if err != nil || origin.Scheme != "https" || origin.Host == "" || origin.User != nil || origin.Path != "" || bucket == nil {
		return errors.New("configure the release's HTTPS origin and private object store")
	}
	var nonce [24]byte
	if _, err = rand.Read(nonce[:]); err != nil {
		return err
	}
	key := "photo-inbox/" + hex.EncodeToString(nonce[:]) + ".upload"
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	header := http.Header{"Content-Type": []string{"image/png"}}
	sign, err := bucket.Client.PresignHeader(ctx, http.MethodPut, bucket.Name, key, 2*time.Minute, nil, header)
	if err != nil {
		return errors.New("unable to create a smoke-test signature")
	}
	endpoint := origin.String() + "/tenant-upload" + sign.RequestURI()
	var file bytes.Buffer
	if err = png.Encode(&file, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		return err
	}
	client := http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	request := func(method string, body io.Reader) (int, error) {
		req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
		if err != nil {
			return 0, errors.New("could not construct smoke request")
		}
		req.Header = header.Clone()
		resp, err := client.Do(req)
		if err != nil {
			return 0, errors.New("photo ingress transport failed")
		}
		defer resp.Body.Close()
		return resp.StatusCode, nil
	}
	defer func() {
		cleanCtx, cancelClean := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancelClean()
		if e := bucket.Client.RemoveObject(cleanCtx, bucket.Name, key, minio.RemoveObjectOptions{}); e != nil {
			err = errors.Join(err, fmt.Errorf("temporary object cleanup failed: %w", e))
		}
	}()
	code, err := request(http.MethodPut, bytes.NewReader(file.Bytes()))
	if err != nil {
		return err
	}
	if code != 200 {
		return fmt.Errorf("signed photo PUT returned HTTP %d", code)
	}
	info, err := bucket.Client.StatObject(ctx, bucket.Name, key, minio.StatObjectOptions{})
	if err != nil || info.Size != int64(file.Len()) || info.ContentType != "image/png" {
		return errors.New("private object metadata differs")
	}
	for _, method := range []string{http.MethodGet, http.MethodDelete} {
		code, err = request(method, nil)
		if err != nil {
			return err
		}
		if code != 404 {
			return fmt.Errorf("ingress %s returned HTTP %d", method, code)
		}
	}
	return nil
}

func main() {
	if err := check(); err != nil {
		log.Fatal(err)
	}
	log.Print("Verified signed PUT, stored content type and size, denied public GET/DELETE, and removed the private test object")
}
