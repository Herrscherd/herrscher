package usage

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/Herrscherd/herrscher/core/internal/boundedlines"
)

const (
	transcriptBuffer   = 1 << 20
	maxTranscriptLine  = 32 << 20
	linesBetweenChecks = 4096
)

func scanTranscript(ctx context.Context, reader io.Reader, visit func(line []byte)) (int64, error) {
	lines := boundedlines.New(bufio.NewReaderSize(reader, transcriptBuffer), maxTranscriptLine)
	var consumed int64
	for count := 1; ; count++ {
		line, err := lines.Next()
		if errors.Is(err, io.EOF) {
			return consumed, nil
		}
		if err != nil {
			return consumed, fmt.Errorf("usage transcript: %w", err)
		}
		if !line.Terminated {
			return consumed, nil
		}
		if !line.TooLong {
			visit(append(line.Data, '\n'))
		}
		consumed += line.Size
		if count%linesBetweenChecks == 0 && ctx.Err() != nil {
			return consumed, ctx.Err()
		}
	}
}
