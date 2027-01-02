package skillcmd

import (
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
)

type diffLineView struct {
	Op     string `json:"op"`
	Text   string `json:"text"`
	change skilllibrary.LineChange
}

type fileDiffView struct {
	File       string         `json:"file"`
	State      string         `json:"state"`
	Binary     bool           `json:"binary"`
	BeforeSize int            `json:"before_bytes"`
	AfterSize  int            `json:"after_bytes"`
	BeforeExec bool           `json:"executable_before"`
	AfterExec  bool           `json:"executable_after"`
	Lines      []diffLineView `json:"lines"`
	Truncated  bool           `json:"truncated"`
	Section    string         `json:"section,omitempty"`
	heading    clitext.Key
}

func fileDiffViews(files []skilllibrary.FileDiff) []fileDiffView {
	var views []fileDiffView
	for index := range files {
		views = append(views, fileDiffViewOf(&files[index]))
	}
	return views
}

func fileDiffViewOf(file *skilllibrary.FileDiff) fileDiffView {
	state, heading := fileChangeOf(file.Change)
	view := fileDiffView{
		File:       file.File,
		State:      state,
		Binary:     file.Binary,
		BeforeSize: file.Before.Bytes,
		AfterSize:  file.After.Bytes,
		BeforeExec: file.Before.Executable,
		AfterExec:  file.After.Executable,
		Truncated:  file.Truncated,
		Section:    file.Section,
		heading:    heading,
	}
	for _, line := range file.Lines {
		view.Lines = append(view.Lines, diffLineView{Op: lineMark(line.Change), Text: line.Text, change: line.Change})
	}
	return view
}

func fileChangeOf(change skilllibrary.FileChange) (string, clitext.Key) {
	switch change {
	case skilllibrary.FileAdded:
		return "added", clitext.HostSkillLibFileAdded
	case skilllibrary.FileRemoved:
		return "removed", clitext.HostSkillLibFileRemoved
	case skilllibrary.FileModified:
		return "modified", clitext.HostSkillLibFileModified
	}
	return "modified", clitext.HostSkillLibFileModified
}

func lineMark(change skilllibrary.LineChange) string {
	switch change {
	case skilllibrary.LineAdded:
		return "+"
	case skilllibrary.LineRemoved:
		return "-"
	case skilllibrary.LineSkipped:
		return "~"
	case skilllibrary.LineSame:
		return " "
	}
	return " "
}

func (c commands) fileDiffText(lang i18n.Language, file *fileDiffView) []string {
	named := clitext.Params{clitext.ParamFile: file.File}
	lines := []string{c.escapedText(lang, file.heading, named)}
	if file.Binary {
		return append(lines, c.escapedText(lang, clitext.HostSkillLibFileBinary, clitext.Params{clitext.ParamFile: file.File, clitext.ParamBefore: file.BeforeSize, clitext.ParamAfter: file.AfterSize}))
	}
	if file.BeforeExec != file.AfterExec {
		lines = append(lines, c.escapedText(lang, executableKey(file.AfterExec), named))
	}
	for _, line := range file.Lines {
		lines = append(lines, c.diffLineText(lang, line))
	}
	if file.Truncated {
		lines = append(lines, c.escapedText(lang, clitext.HostSkillLibProposalTruncated, nil))
	}
	return lines
}

func (c commands) diffLineText(lang i18n.Language, line diffLineView) string {
	if line.change == skilllibrary.LineSkipped {
		return c.escapedText(lang, clitext.HostSkillLibProposalCut, nil)
	}
	return line.Op + " " + escapedLines(line.Text)
}

func executableKey(executable bool) clitext.Key {
	if executable {
		return clitext.HostSkillLibFileExecOn
	}
	return clitext.HostSkillLibFileExecOff
}
