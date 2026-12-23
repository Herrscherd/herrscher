package host

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type prUnrecordedView struct {
	Recorded bool `json:"recorded"`
}

type prRecordedView struct {
	Recorded     bool          `json:"recorded"`
	Number       int           `json:"number"`
	URL          string        `json:"url"`
	State        string        `json:"state"`
	Draft        bool          `json:"draft"`
	Merge        string        `json:"merge"`
	Checks       string        `json:"checks"`
	HeadSHA      string        `json:"headSha"`
	Revision     string        `json:"revision"`
	LatestReview string        `json:"latestReview"`
	Review       *prReviewView `json:"review,omitempty"`
}

func (p sessionPRs) show(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	ctx, cancel := context.WithTimeout(ctx, p.forgeLimit)
	defer cancel()
	result, err := p.readShow(ctx, input)
	return result, p.retryOnDeadline(ctx, input.Get(paramName), err)
}

func (p sessionPRs) readShow(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	name := input.Get(paramName)
	sess, err := p.session(name)
	if err != nil {
		return contracts.Result{}, err
	}
	language := namedSessionLanguage(p.store, name, p.lang())
	record := p.recordOf(sess)
	if record.Number == 0 {
		return p.showUnrecorded(language, name, input.JSON)
	}
	if err := p.admitSession(ctx, language, name, sess, contracts.EffectRead); err != nil {
		return contracts.Result{}, err
	}
	if input.JSON {
		return cli.Data(marshalJSON(recordedView(record)))
	}
	return p.showRecordedText(language, record)
}

func (p sessionPRs) showUnrecorded(language i18n.Language, name string, asJSON bool) (contracts.Result, error) {
	if asJSON {
		return cli.Data(marshalJSON(prUnrecordedView{Recorded: false}))
	}
	text, err := p.messages.Text(language, clitext.SessionPRNoneRecorded, clitext.Params{clitext.ParamName: escapeLine(name)})
	return cli.Data(text, err)
}

func (p sessionPRs) showRecordedText(language i18n.Language, record state.PullRequestRecord) (contracts.Result, error) {
	stateText, err := p.stateWord(language, record.State)
	if err != nil {
		return contracts.Result{}, err
	}
	mergeText, err := p.mergeWord(language, record.Merge)
	if err != nil {
		return contracts.Result{}, err
	}
	text, err := p.messages.Text(language, clitext.SessionPRShow, clitext.Params{
		clitext.ParamNumber: record.Number,
		clitext.ParamState:  stateText,
		clitext.ParamMerge:  mergeText,
		clitext.ParamURL:    escapeLine(record.URL),
	})
	if err != nil {
		return cli.Data(text, err)
	}
	review, err := p.reviewText(language, record.Review, record.HeadSHA)
	if err != nil {
		return contracts.Result{}, err
	}
	if review != "" {
		text += "\n" + review
	}
	return cli.Data(text, nil)
}

func recordedView(record state.PullRequestRecord) prRecordedView {
	return prRecordedView{
		Recorded:     true,
		Number:       record.Number,
		URL:          record.URL,
		State:        clitext.PullRequestStateID(record.State),
		Draft:        record.Draft,
		Merge:        record.Merge.String(),
		Checks:       record.Checks.String(),
		HeadSHA:      record.HeadSHA,
		Revision:     string(record.Revision),
		LatestReview: string(record.LatestReview),
		Review:       reviewViewOf(record.Review, record.HeadSHA),
	}
}
