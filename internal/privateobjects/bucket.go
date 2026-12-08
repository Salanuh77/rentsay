package privateobjects

import (
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"os"
)

type Bucket struct {
	Client *minio.Client
	Name   string
}

func Configured() *Bucket {
	host, bucket := os.Getenv("S3_ENDPOINT"), os.Getenv("S3_BUCKET")
	key, secret := os.Getenv("S3_ACCESS_KEY"), os.Getenv("S3_SECRET_KEY")
	if host == "" || bucket == "" || key == "" || secret == "" {
		return nil
	}
	c, e := minio.New(host, &minio.Options{Creds: credentials.NewStaticV4(key, secret, ""), Region: os.Getenv("S3_REGION"), Secure: os.Getenv("S3_TLS") != "false"})
	if e != nil {
		return nil
	}
	return &Bucket{c, bucket}
}
