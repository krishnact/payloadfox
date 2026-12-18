package connector

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"
	"time"
)

// This file holds the hand-rolled AWS SigV4 signer shared by the AWS
// connectors (s3/minio, sqs). The codebase deliberately avoids the AWS SDK;
// the algorithm is fully specified and stdlib crypto is enough.
// https://docs.aws.amazon.com/IAM/latest/UserGuide/reference_sigv.html

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key, data []byte) []byte {
	h := hmac.New(sha256.New, key)
	h.Write(data)
	return h.Sum(nil)
}

// signAWSV4 builds the SigV4 Authorization header (and echoes the x-amz-date
// it was computed with) for one AWS request: any service, method, query, or
// payload. canonicalURI is the percent-escaped path and canonicalQuery the
// escaped query string in sorted order ("" when the parameters ride in the
// POST body, as SQS does). headers must carry the exact lowercase names of
// the headers that will be sent ("host" is mandatory); their values are
// trimmed per the signing rules. now is injected so tests are deterministic;
// production passes time.Now().UTC().
func signAWSV4(service, region, accessKey, secretKey, method, canonicalURI, canonicalQuery string, headers map[string]string, payload []byte, now time.Time) (auth, amzDate string) {
	amzDate = now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")

	names := make([]string, 0, len(headers))
	for k := range headers {
		names = append(names, k)
	}
	sort.Strings(names)
	var ch strings.Builder
	for _, k := range names {
		ch.WriteString(k)
		ch.WriteByte(':')
		ch.WriteString(strings.TrimSpace(headers[k]))
		ch.WriteByte('\n')
	}
	signedHeaders := strings.Join(names, ";")
	payloadHash := sha256Hex(payload)

	canonicalRequest := strings.Join([]string{
		method, canonicalURI, canonicalQuery, ch.String(), signedHeaders, payloadHash,
	}, "\n")

	scope := dateStamp + "/" + region + "/" + service + "/aws4_request"
	stringToSign := "AWS4-HMAC-SHA256\n" + amzDate + "\n" + scope + "\n" + sha256Hex([]byte(canonicalRequest))

	kDate := hmacSHA256([]byte("AWS4"+secretKey), []byte(dateStamp))
	kRegion := hmacSHA256(kDate, []byte(region))
	kService := hmacSHA256(kRegion, []byte(service))
	kSigning := hmacSHA256(kService, []byte("aws4_request"))
	signature := hex.EncodeToString(hmacSHA256(kSigning, []byte(stringToSign)))

	auth = "AWS4-HMAC-SHA256 Credential=" + accessKey + "/" + scope +
		", SignedHeaders=" + signedHeaders + ", Signature=" + signature
	return auth, amzDate
}
