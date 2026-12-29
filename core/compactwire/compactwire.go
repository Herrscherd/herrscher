package compactwire

import (
	"encoding/json"
	"errors"
	"fmt"
	"unicode/utf8"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

var ErrNoCompactor = errors.New("backend implements no compaction")

var ErrNoticeMalformed = errors.New("compaction notice malformed")

const (
	maxTextBytes   = 4 << 10
	truncationMark = "..."
)

func EncodeNotice(notice contracts.Notice) (string, error) {
	if notice.Code == 0 {
		return "", nil
	}
	body, err := json.Marshal(BoundNotice(notice))
	if err != nil {
		return "", fmt.Errorf("notice code %d: %w", notice.Code, err)
	}
	return string(body), nil
}

func DecodeNotice(value string) (contracts.Notice, error) {
	if value == "" {
		return contracts.Notice{}, nil
	}
	var notice contracts.Notice
	if err := json.Unmarshal([]byte(value), &notice); err != nil {
		return contracts.Notice{}, fmt.Errorf("%w: %w", ErrNoticeMalformed, err)
	}
	return notice, nil
}

func BoundNotice(notice contracts.Notice) contracts.Notice {
	bounded := make([]contracts.Arg, 0, len(notice.Args))
	for _, arg := range notice.Args {
		bounded = append(bounded, boundArg(arg))
	}
	return contracts.Notice{Code: notice.Code, Args: bounded}
}

func Bound(text string) string {
	if len(text) <= maxTextBytes {
		return text
	}
	return cutUTF8(text, maxTextBytes) + truncationMark
}

func boundArg(arg contracts.Arg) contracts.Arg {
	text, isText := arg.Value().(string)
	if !isText {
		return arg
	}
	bounded := Bound(text)
	if bounded == text {
		return arg
	}
	if arg.Kind() == contracts.ArgRef {
		return contracts.Ref(arg.Name(), bounded)
	}
	return contracts.Text(arg.Name(), bounded)
}

func cutUTF8(text string, limit int) string {
	cut := limit
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut]
}
