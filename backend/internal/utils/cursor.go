package utils

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// ErrInvalidCursor is returned for a cursor that was not produced by
// EncodeCursor. Handlers turn it into a 400 instead of silently restarting the
// page, which would loop forever in a client.
var ErrInvalidCursor = errors.New("invalid cursor")

// EncodeCursor renders a keyset position as an opaque token, so clients do not
// build their own and couple to the ordering columns.
func EncodeCursor(t time.Time, id uint) string {
	raw := fmt.Sprintf("%d:%d", t.UTC().UnixNano(), id)
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

// DecodeCursor reverses EncodeCursor.
func DecodeCursor(raw string) (time.Time, uint, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(raw))
	if err != nil {
		return time.Time{}, 0, ErrInvalidCursor
	}

	parts := strings.SplitN(string(decoded), ":", 2)
	if len(parts) != 2 {
		return time.Time{}, 0, ErrInvalidCursor
	}

	nanos, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return time.Time{}, 0, ErrInvalidCursor
	}
	id, err := strconv.ParseUint(parts[1], 10, 64)
	if err != nil || id == 0 {
		return time.Time{}, 0, ErrInvalidCursor
	}

	return time.Unix(0, nanos).UTC(), uint(id), nil
}
