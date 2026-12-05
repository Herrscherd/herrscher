package bridge

import "io"

func closeAndWarn(c io.Closer) {
	if err := c.Close(); err != nil {
		currentLogger().Warn("close failed", "err", err)
	}
}
