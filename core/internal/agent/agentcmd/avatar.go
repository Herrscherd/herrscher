package agentcmd

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	verbAvatar   = "avatar"
	verbStore    = "store"
	verbVersions = "versions"
	verbFrame    = "frame"
	verbContent  = "content"
	paramFile    = "file"
	paramZoom    = "zoom"
	paramTurn    = "turn"
	paramX       = "x"
	paramY       = "y"
	paramBank    = "bank"
	paramHash    = "hash"
)

var (
	errMissingFile  = localized.NewSentinel(clitext.HostErrMissingAvatarFile, "missing picture file")
	errMissingValue = localized.NewSentinel(clitext.HostErrMissingAvatarValue, "missing picture value")
)

type avatarStoredView struct {
	Value string `json:"value"`
}

type avatarContentView struct {
	Format string `json:"format"`
	Data   string `json:"data"`
}

type servedPicture struct {
	Data string `json:"data"`
}

func (c commands) avatarGroup() (command.GroupNode, error) {
	var failures []error
	leaf := func(verb string, effect contracts.Effect, run runner) command.LeafNode {
		return command.Leaf(cli.TreeName(verb, &failures), effect, c.explained(run))
	}
	node := command.Group(
		cli.TreeName(verbAvatar, &failures),
		leaf(verbStore, contracts.EffectWrite, c.avatarStore).Access(agentResource).
			Param(paramName, clitext.CmdParamAgentShowName, true).Operand().
			Param(paramFile, clitext.CmdParamAvatarFile, true),
		leaf(verbVersions, contracts.EffectRead, c.avatarVersions).
			Param(paramName, clitext.CmdParamAgentShowName, true).Operand(),
		leaf(verbFrame, contracts.EffectWrite, c.avatarFrame).Access(agentResource).
			Param(paramName, clitext.CmdParamAgentShowName, true).Operand().
			Param(paramZoom, clitext.CmdParamAvatarZoom, true).
			Param(paramTurn, clitext.CmdParamAvatarTurn, true).
			Param(paramX, clitext.CmdParamAvatarX, true).
			Param(paramY, clitext.CmdParamAvatarY, true),
		leaf(verbContent, contracts.EffectRead, c.avatarContent).
			Param(paramValue, clitext.CmdParamAgentValue, true).Operand().
			Param(paramZoom, clitext.CmdParamAvatarZoom, false).
			Param(paramTurn, clitext.CmdParamAvatarTurn, false).
			Param(paramX, clitext.CmdParamAvatarX, false).
			Param(paramY, clitext.CmdParamAvatarY, false),
	)
	return node, errors.Join(failures...)
}

func (c commands) avatarStore(_ context.Context, input command.Input) (contracts.Result, error) {
	name, err := namedAgent(input)
	if err != nil {
		return contracts.Result{}, err
	}
	path, given := input.Lookup(paramFile)
	if !given {
		return contracts.Result{}, errMissingFile
	}
	content, err := readPictureFile(path)
	if err != nil {
		return contracts.Result{}, err
	}
	value, err := c.Agents.StoreAvatar(name, content)
	if err != nil {
		return contracts.Result{}, err
	}
	return rendered(avatarStoredView{Value: value}, c.text(clitext.HostAgentAvatarStored, clitext.Params{clitext.ParamValue: value})), nil
}

func readPictureFile(path string) ([]byte, error) {
	file, err := os.Open(filepath.Clean(path))
	if err != nil {
		return nil, fmt.Errorf("open picture: %w", err)
	}
	content, readErr := io.ReadAll(io.LimitReader(file, agent.MaxAvatarBytes+1))
	closeErr := file.Close()
	if joined := errors.Join(readErr, closeErr); joined != nil {
		return nil, fmt.Errorf("read picture: %w", joined)
	}
	return content, nil
}

func (c commands) avatarVersions(_ context.Context, input command.Input) (contracts.Result, error) {
	name, err := namedAgent(input)
	if err != nil {
		return contracts.Result{}, err
	}
	versions, err := c.Agents.AvatarVersions(name)
	if err != nil {
		return contracts.Result{}, err
	}
	return rendered(cli.Rows(versions), c.avatarVersionsText(versions)), nil
}

func (c commands) avatarVersionsText(versions []agent.AvatarVersion) string {
	if len(versions) == 0 {
		return c.text(clitext.HostAgentAvatarVersionsEmpty, nil)
	}
	var out strings.Builder
	for index := range versions {
		fmt.Fprintf(&out, "%s %s\n", versions[index].CreatedAt.Format(time.RFC3339), versions[index].Value)
	}
	return out.String()
}

func (c commands) avatarFrame(ctx context.Context, input command.Input) (contracts.Result, error) {
	name, err := namedAgent(input)
	if err != nil {
		return contracts.Result{}, err
	}
	frame, err := frameOf(input)
	if err != nil {
		return contracts.Result{}, err
	}
	if setErr := c.Agents.SetAvatarFrame(name, frame); setErr != nil {
		return contracts.Result{}, setErr
	}
	return c.followedSaid(ctx, name, c.imageFollow(), clitext.HostAgentAvatarFrameSet, clitext.Params{clitext.ParamName: name}), nil
}

func (c commands) avatarContent(ctx context.Context, input command.Input) (contracts.Result, error) {
	value, given := input.Lookup(paramValue)
	if !given {
		return contracts.Result{}, errMissingValue
	}
	content, err := c.avatarPicture(ctx, value)
	if err != nil {
		return contracts.Result{}, err
	}
	format, err := agent.CheckPicture(content)
	if err != nil {
		return contracts.Result{}, err
	}
	if framed(input) {
		frame, frameErr := frameOf(input)
		if frameErr != nil {
			return contracts.Result{}, frameErr
		}
		content, err = agent.RenderAvatarFrame(content, frame)
		if err != nil {
			return contracts.Result{}, err
		}
		format = agent.PicturePNG
	}
	view := avatarContentView{Format: format, Data: base64.StdEncoding.EncodeToString(content)}
	return rendered(view, c.text(clitext.HostAgentAvatarContent, clitext.Params{clitext.ParamFormat: format})), nil
}

func (c commands) avatarPicture(ctx context.Context, value string) ([]byte, error) {
	if picture, found := agent.ParseBankPicture(value); found {
		return c.bankPicture(ctx, picture)
	}
	return c.Agents.ReadAvatar(value)
}

func (c commands) bankPicture(ctx context.Context, picture agent.BankPicture) ([]byte, error) {
	if c.Plugin == nil {
		return nil, &agent.AvatarRefusedError{Reason: agent.AvatarRefusedMissing}
	}
	args := slices.Concat([]string{picture.Family, verbContent}, cli.FlagArg(paramBank, picture.Bank), cli.FlagArg(paramHash, picture.Hash))
	result, err := c.Plugin(ctx, args)
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(result.Data())
	if err != nil {
		return nil, fmt.Errorf("encode bank picture: %w", err)
	}
	var served servedPicture
	if err = json.Unmarshal(encoded, &served); err != nil {
		return nil, fmt.Errorf("decode bank picture: %w", err)
	}
	content, err := base64.StdEncoding.DecodeString(served.Data)
	if err != nil {
		return nil, &agent.AvatarRefusedError{Reason: agent.AvatarRefusedFormat}
	}
	return content, nil
}

func framed(input command.Input) bool {
	for _, param := range []string{paramZoom, paramTurn, paramX, paramY} {
		if _, given := input.Lookup(param); given {
			return true
		}
	}
	return false
}

func frameOf(input command.Input) (agent.AvatarFrame, error) {
	zoom, err := intParam(input, paramZoom)
	if err != nil {
		return agent.AvatarFrame{}, err
	}
	turn, err := intParam(input, paramTurn)
	if err != nil {
		return agent.AvatarFrame{}, err
	}
	offsetX, err := floatParam(input, paramX)
	if err != nil {
		return agent.AvatarFrame{}, err
	}
	offsetY, err := floatParam(input, paramY)
	if err != nil {
		return agent.AvatarFrame{}, err
	}
	return agent.AvatarFrame{Zoom: zoom, Turn: turn, X: offsetX, Y: offsetY}, nil
}

func intParam(input command.Input, param string) (int, error) {
	text, _ := input.Lookup(param)
	value, err := strconv.Atoi(text)
	if err != nil {
		return 0, &agent.ProfileValueError{Field: param, Value: text}
	}
	return value, nil
}

func floatParam(input command.Input, param string) (float64, error) {
	text, _ := input.Lookup(param)
	value, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, &agent.ProfileValueError{Field: param, Value: text}
	}
	return value, nil
}
