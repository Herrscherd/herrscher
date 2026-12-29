package outfiles

import (
	"context"
	"log/slog"
	"os"
	"slices"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
)

const (
	batchTimeout  = 2 * time.Minute
	filesPerBatch = 10
	bytesPerBatch = 9 << 20
	bytesUnknown  = bytesPerBatch + 1
)

// Parcel is files on their way to one conversation. Unsent is told the files of each batch that did not
// leave.
type Parcel struct {
	Sender       gateway.FileSender
	Conversation contracts.Conversation
	Files        []contracts.OutboundFile
	Unsent       func(files []contracts.OutboundFile)
	Log          *slog.Logger
}

// Send hands the files over in batches a gateway can carry. A batch that fails does not stop the next
// ones, a cancelled ctx does.
func (p *Parcel) Send(ctx context.Context) {
	batches := inBatches(p.Files, p.size)
	for position, batch := range batches {
		if ctx.Err() != nil {
			p.Unsent(slices.Concat(batches[position:]...))
			return
		}
		p.sendBatch(ctx, batch)
	}
}

func (p *Parcel) sendBatch(ctx context.Context, batch []contracts.OutboundFile) {
	batchCtx, cancel := context.WithTimeout(ctx, batchTimeout)
	defer cancel()
	if _, err := p.Sender.SendFiles(batchCtx, p.Conversation, "", "", batch); err != nil {
		p.Log.Warn("reply files not sent", "gateway", p.Conversation.Gateway, "err", err)
		p.Unsent(batch)
	}
}

func (p *Parcel) size(file contracts.OutboundFile) int64 {
	info, err := os.Stat(file.Path)
	if err != nil {
		p.Log.Warn("outbound file not measured", "file", file.Name, "err", err)
		return bytesUnknown
	}
	return info.Size()
}

func inBatches(files []contracts.OutboundFile, sizeOf func(contracts.OutboundFile) int64) [][]contracts.OutboundFile {
	var batches [][]contracts.OutboundFile
	var batch []contracts.OutboundFile
	var batchBytes int64
	for _, file := range files {
		size := sizeOf(file)
		if len(batch) > 0 && (len(batch) == filesPerBatch || batchBytes+size > bytesPerBatch) {
			batches = append(batches, batch)
			batch, batchBytes = nil, 0
		}
		batch = append(batch, file)
		batchBytes += size
	}
	if len(batch) > 0 {
		batches = append(batches, batch)
	}
	return batches
}

// SendersOf returns, by kind, the gateways that take files.
func SendersOf(gateways []gateway.Gateway) map[string]gateway.FileSender {
	senders := make(map[string]gateway.FileSender, len(gateways))
	for _, chatGateway := range gateways {
		if sender, ok := chatGateway.(gateway.FileSender); ok {
			senders[chatGateway.Manifest().Kind] = sender
		}
	}
	return senders
}
