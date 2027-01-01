// Package imagemodel asks our own image model whether a picture is explicit. The model runs
// in the container of the folder image-model, so no picture leaves our servers (DEC-163).
package imagemodel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"
)

// maxWait is how long one check may take, so the caller has an answer within 10 seconds.
const maxWait = 9 * time.Second

// Check sends a JPEG to the model at this address. It returns a number from 0 (normal) to
// 1 (explicit). After an error the picture is not checked, so never treat it as clean.
func Check(ctx context.Context, address string, jpeg []byte) (float64, error) {
	start := time.Now()
	number, err := ask(ctx, address, jpeg)
	// The number says something about a user's picture, so it is never logged.
	if err != nil {
		slog.Error("picture not checked", "duration", time.Since(start), "error", err)
		return 0, err
	}
	slog.Info("picture checked", "duration", time.Since(start))
	return number, nil
}

// ask does the work of Check, without the log.
func ask(ctx context.Context, address string, jpeg []byte) (float64, error) {
	ctx, cancel := context.WithTimeout(ctx, maxWait)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "POST", address+"/check", bytes.NewReader(jpeg))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "image/jpeg")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("the image model answered %d", res.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<10)) // a real answer is much shorter
	if err != nil {
		return 0, err
	}

	// Go idea: a pointer (*float64) is nil when the number is missing. A plain float64 would
	// then be 0, which means "normal".
	var answer struct{ NSFW *float64 }
	if json.Unmarshal(body, &answer) != nil || answer.NSFW == nil || *answer.NSFW < 0 || *answer.NSFW > 1 {
		return 0, errors.New("the image model gave a strange answer")
	}
	return *answer.NSFW, nil
}
