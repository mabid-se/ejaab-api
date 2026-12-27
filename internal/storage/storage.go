// Package storage keeps files in Cloudflare R2. Every bucket is private: a file
// can only be opened with a link that the API signs.
package storage

import (
	"bytes"
	"context"
	"errors"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

const (
	linkLifetime = 15 * time.Minute
	// maxWait is how long R2 may take, so a silent R2 can't keep the user waiting.
	maxWait = 20 * time.Second
)

// errOff is returned while R2 is not set up.
var errOff = errors.New("file storage is off: an R2 setting is missing, see .env.example")

// Bucket is one place for files in R2.
type Bucket struct {
	name   string
	client *s3.Client // nil while R2 is not set up
}

// EUAddress returns the address of an account's buckets in the European Union, or
// "" without an account ID.
func EUAddress(accountID string) string {
	if accountID == "" {
		return ""
	}
	return "https://" + accountID + ".eu.r2.cloudflarestorage.com"
}

// NewBucket prepares a bucket. It doesn't connect yet. If a value is empty, the
// bucket is off: the server still starts, and each use returns an error.
func NewBucket(address, keyID, secret, name string) Bucket {
	if address == "" || keyID == "" || secret == "" || name == "" {
		return Bucket{}
	}
	// R2 works like Amazon's storage, S3, so Amazon's library can talk to it.
	return Bucket{name: name, client: s3.New(s3.Options{
		BaseEndpoint: aws.String(address),
		Region:       "auto", // R2 has no regions
		Credentials:  credentials.NewStaticCredentialsProvider(keyID, secret, ""),
		UsePathStyle: true, // the bucket's name comes after the address, not in front of it
		// Newer checksums that S3 has but R2 doesn't fully support are left out.
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
		ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired,
	})}
}

// SaveJPEG stores a picture.
func (b Bucket) SaveJPEG(ctx context.Context, file string, picture []byte) error {
	if b.client == nil {
		return errOff
	}
	ctx, cancel := context.WithTimeout(ctx, maxWait)
	defer cancel()
	_, err := b.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: &b.name, Key: &file, Body: bytes.NewReader(picture), ContentType: aws.String("image/jpeg"),
	})
	return err
}

// Delete removes a file. It is no error if the file doesn't exist.
func (b Bucket) Delete(ctx context.Context, file string) error {
	if b.client == nil {
		return errOff
	}
	ctx, cancel := context.WithTimeout(ctx, maxWait)
	defer cancel()
	_, err := b.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: &b.name, Key: &file})
	return err
}

// Link returns an address that opens a file for 15 minutes. Never log it: anyone
// who has it can open the file. It is made here, without asking R2.
func (b Bucket) Link(ctx context.Context, file string) (string, error) {
	if b.client == nil {
		return "", errOff
	}
	signed, err := s3.NewPresignClient(b.client).PresignGetObject(ctx,
		&s3.GetObjectInput{Bucket: &b.name, Key: &file}, s3.WithPresignExpires(linkLifetime))
	if err != nil {
		return "", err
	}
	return signed.URL, nil
}
