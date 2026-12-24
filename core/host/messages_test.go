package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/i18n/i18ntest"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/historywire"
)

func hostLocaleSource(t *testing.T) fs.FS {
	t.Helper()
	sub, err := fs.Sub(hostLocales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	return sub
}

func TestHostCatalogIsParityComplete(t *testing.T) {
	i18ntest.Check(t, hostLocaleSource(t))
}

func TestEnglishCatalogDescriptionsAreEnglish(t *testing.T) {
	raw, err := fs.ReadFile(hostLocaleSource(t), "en.json")
	if err != nil {
		t.Fatal(err)
	}
	var entries []struct {
		ID          string `json:"id"`
		Description string `json:"description"`
	}
	if err := json.Unmarshal(raw, &entries); err != nil {
		t.Fatal(err)
	}
	frenchWords := map[string]bool{"le": true, "la": true, "les": true, "un": true, "une": true, "des": true, "du": true, "de": true, "est": true, "pas": true, "sans": true, "pour": true, "dans": true, "qui": true}
	for _, entry := range entries {
		if strings.ContainsAny(entry.Description, "àâçéèêëîïôûùüÿœ") {
			t.Errorf("%s: description %q is not in English", entry.ID, entry.Description)
		}
		for _, word := range strings.Fields(strings.ToLower(entry.Description)) {
			if frenchWords[strings.Trim(word, ".,;:")] {
				t.Errorf("%s: description %q is not in English", entry.ID, entry.Description)
			}
		}
	}
}

func TestHostCatalogDeclaresEveryKeyWithItsParameters(t *testing.T) {
	declared := map[string][]string{
		string(msgCoordinationFanoutPartial):          {"Count"},
		string(msgCoordinationFanoutPartialOrphan):    {"Count", "Notice"},
		string(msgCoordinationRouteRefused):           nil,
		string(msgCoordinationSealRefused):            nil,
		string(msgCoordinationMergeRefused):           nil,
		string(msgCoordinationHandoffRefused):         nil,
		string(msgWarnCoordinationRefused):            {"Name", "Refusal"},
		string(msgCompactionNoEffect):                 {"Percent"},
		string(msgDelegateRole):                       {"Name", "Role", "Model"},
		string(msgDelegateUnknownRole):                {"Agent", "Role"},
		string(msgDelegateEmptySlashRole):             {"Agent"},
		string(msgDelegateNoAgentName):                {},
		string(msgDelegateNoVendor):                   {"Agent", "Role", "Model"},
		string(msgDelegateModelMismatch):              {"Agent", "Role", "Requested", "Mapped"},
		string(msgDelegateRoleConflict):               {"Agent", "Role", "Slash"},
		string(msgDelegateModelWithoutRole):           {"Agent", "Model"},
		string(msgRouteNoRoleAgent):                   {"Role"},
		string(msgModelUnknown):                       {"Model", "Policy"},
		string(msgModelUnknownSignedOut):              {"Model", "Policy", "Logins"},
		string(msgWorkerModelsUnreadablePermission):   {"Name"},
		string(msgWorkerModelsUnreadableDirectory):    {"Name"},
		string(msgWorkerModelsUnreadableOther):        {"Name"},
		string(msgWorkerModelsUnreadableDanglingLink): {"Name"},
		string(msgWorkerModelsMissingSeparator):       {"Name", "Line"},
		string(msgWorkerModelsInvalidRole):            {"Name", "Line"},
		string(msgWorkerModelsInvalidModel):           {"Name", "Line"},
		string(msgWorkerModelsDuplicateRole):          {"Name", "Line"},
		string(msgModelBackendMismatch):               {"Model", "Owner", "Requested"},
		string(msgModelEffortNone):                    {"Model"},
		string(msgModelEffortUnsupported):             {"Model", "Effort", "Offered"},
		string(msgModelEffortNeedsModel):              {"Effort"},
		string(msgModelEffortSet):                     nil,
		string(msgCoordinationRouted):                 {"Agent", "Session"},
		string(msgCoordinationSealed):                 {"Node"},
		string(msgCoordinationMerged):                 {"Lead"},
		string(msgCoordinationMergeApplied):           {"Worker", "Lead"},
		string(msgCoordinationMergeUpToDate):          {"Worker", "Lead"},
		string(msgCoordinationMergeConflict):          {"Worker", "Conflicts"},
		string(msgCoordinationLaunched):               {"Count", "Workers"},
		string(msgCoordinationOrphaned):               {"Name"},
		string(msgCoordinationSeedTimedOut):           {"Name"},

		string(msgOutboundRefused):   {"Names"},
		string(msgOutboundUnsent):    {"Names"},
		string(msgOutboundFailed):    {"Names"},
		string(msgOutboundElsewhere): {"Names"},
		string(msgOutboundUnnamed):   nil,

		string(msgAccountHome):                     nil,
		string(msgAccountProfileOpen):              nil,
		string(msgSessionRead):                     nil,
		string(msgGatewayModel):                    {"Model"},
		string(msgGatewayBaseURL):                  nil,
		string(msgGatewayKeyProxy):                 nil,
		string(msgCheckpointRewindResume):          {"Name"},
		string(msgForkFailed):                      {"Name"},
		string(msgForkCheckpointNotApplied):        {"Name", "Position"},
		string(msgForkNotTaken):                    {"Name", "Position"},
		string(msgForkNotResumed):                  {"Name"},
		string(msgSessionNotCheckpointable):        {"Name"},
		string(msgSessionTurnInFlight):             {"Name"},
		string(msgCheckpointIndex):                 {"Got"},
		string(msgCommandSocketDecode):             nil,
		string(msgCommandSocketAbsent):             {"Path"},
		string(msgCommandSocketDial):               {"Path"},
		string(msgCompactionAt):                    nil,
		string(msgCompactionStack):                 nil,
		string(msgCompactionStackNamed):            {"Name"},
		string(msgCompactionStageTrigger):          {"Name", "Percent"},
		string(msgCoordinationWrap):                nil,
		string(msgCoordinationRefused):             nil,
		string(msgCoordinationCreate):              {"Name"},
		string(msgHandoffWrap):                     nil,
		string(msgDelegateWrap):                    nil,
		string(msgReportWrap):                      nil,
		string(msgReportRefused):                   nil,
		string(msgMergeWrap):                       nil,
		string(msgMergeRefused):                    nil,
		string(msgSealWrap):                        nil,
		string(msgSealRefused):                     nil,
		string(msgFanoutWrap):                      nil,
		string(msgRouteWrap):                       nil,
		string(msgDaemonEventsSocket):              {"Path"},
		string(msgDaemonSocketTaken):               {"Path"},
		string(msgDaemonInstanceLocked):            {"Path"},
		string(msgDaemonAttachments):               nil,
		string(msgHostsClone):                      {"Host", "Project"},
		string(msgHostsAlternatives):               {"Offers"},
		string(msgHostsAlternativesNone):           nil,
		string(msgHostsOfferCommand):               {"Session", "Host"},
		string(msgHostsOfferCommandProject):        {"Session", "Host", "Project"},
		string(msgHostsOfferFree):                  {"Command", "Count"},
		string(msgHostsOfferUnlimited):             {"Command"},
		string(msgLockDir):                         nil,
		string(msgLockState):                       nil,
		string(msgMemoryWrap):                      nil,
		string(msgModelsCacheRead):                 nil,
		string(msgModelsCacheDecode):               nil,
		string(msgModelsCacheEncode):               nil,
		string(msgModelsCacheDir):                  nil,
		string(msgModelsCacheDirOpen):              nil,
		string(msgModelsCacheReplace):              nil,
		string(msgProvisionSmoke):                  {"Host"},
		string(msgProvisionDeadline):               {"Limit"},
		string(msgAddDeadline):                     {"Limit"},
		string(msgAddCancelled):                    nil,
		string(msgAddCleanup):                      {"Cleanup"},
		string(msgRemoteStageAgent):                {"Name"},
		string(msgRemotePackAgent):                 {"Name"},
		string(msgRemoteNoRemote):                  {"Category"},
		string(msgRemoteUnavailable):               {"Attempts", "Category", "Elapsed"},
		string(msgRemoteExtractArchive):            {"Path"},
		string(msgRemoteExtractMember):             {"Member"},
		string(msgRemoteUnsafeMember):              {"Member", "Root"},
		string(msgRemoteGatewayEnvUnsupported):     {"Model"},
		string(msgRemoteAccountUnsupported):        {"Account"},
		string(msgApprovalPrompt):                  {"Request"},
		string(msgAccessPrompt):                    {"Connection", "Person"},
		string(msgApprovalHint):                    {"Command", "Help"},
		string(msgSeedConsolidate):                 {"Elapsed", "Name"},
		string(msgSeedTimeoutAboveCap):             {"Max", "Source", "Value"},
		string(msgSeedLateTranscript):              {"Name"},
		string(msgSeedLateEvent):                   {"Name"},
		string(msgSeedLateUsage):                   {"Name"},
		string(msgSeedLateResume):                  {"Name"},
		string(msgServeInstanceIDMismatch):         {"Have", "Remedy", "Source", "Want"},
		string(msgServeInstanceIDInvalid):          {"Source", "Value"},
		string(msgServeInstanceIDInvalidOwner):     {"Derived", "Source", "Value"},
		string(msgServeInstancePersist):            nil,
		string(msgServeLoadState):                  nil,
		string(msgServeCompaction):                 nil,
		string(msgServeIssueTrigger):               nil,
		string(msgServeWebhook):                    nil,
		string(msgServeIssueTask):                  {"Number", "Title", "URL", "Body"},
		string(msgPluginKindReserved):              {"Name"},
		string(msgPluginKindClaimedByConnector):    {"Name"},
		string(msgPluginRefused):                   {"Name", "Reason"},
		string(msgPluginMemoryFamilyClosed):        {"Families", "Path"},
		string(msgServeRegistry):                   nil,
		string(msgServeSchedulerClock):             nil,
		string(msgServeSchedulerTick):              nil,
		string(msgServeConfig):                     nil,
		string(msgServeKeyProxy):                   nil,
		string(msgServeOutbox):                     nil,
		string(msgServeDeviceListen):               nil,
		string(msgServeDeviceTailscale):            nil,
		string(msgSessionPercent):                  {"Raw"},
		string(msgSessionSince):                    {"Raw"},
		string(msgSessionGoLive):                   {"Name"},
		string(msgLockUnsafe):                      {"Path"},
		string(msgRuntimeUnsafeDir):                {"Path"},
		string(msgRuntimeUnsafeDirSymlink):         {"Path"},
		string(msgRuntimeUnsafeDirForeignOwner):    {"Path"},
		string(msgRuntimeUnsafeDirOpenAccess):      {"Path"},
		string(msgHandoffBriefFrom):                {"Source"},
		string(msgHandoffAccountInherited):         {"Account", "Command", "Source"},
		string(msgHandoffNotDelivered):             {"Name"},
		string(msgTurnBudgetRefused):               {"Reason"},
		string(msgTurnBudgetRefusedParked):         {"Reason"},
		string(msgTurnBudgetRefusedParkedDay):      nil,
		string(msgTurnParkInterrupted):             {"Author", "Excerpt"},
		string(msgTurnParkStoreFailed):             nil,
		string(msgTurnMemberLeft):                  {"Name"},
		string(msgPauseReasonCost):                 nil,
		string(msgPauseTokens):                     nil,
		string(msgPauseCohortCost):                 nil,
		string(msgPauseCohortTokens):               nil,
		string(msgPauseWorkdirGone):                nil,
		string(msgPauseDayCost):                    nil,
		string(msgCoordinationReportRefused):       nil,
		string(msgCoordinationReportDelivered):     {"Parent"},
		string(msgCoordinationDelegateRefused):     nil,
		string(msgCoordinationOrphanNotice):        {"Name"},
		string(msgCoordinationOrphanReportRefused): {"Name"},
		string(msgWarnSessionStart):                {"Name"},
		string(msgWarnSessionStartRecovered):       {"Name"},
		string(msgWarnSessionCheckpoint):           {"Name"},
		string(msgWarnSelfToolsHandEdited):         {"Name", "Path"},
		string(msgWarnSessionReadCursor):           {"Name"},
		string(msgWarnSessionReadEmpty):            {"Name", "Channel"},
		string(msgWarnSessionResumeToken):          {"Name"},
		string(msgWarnSessionTurnMarkSet):          {"Name"},
		string(msgWarnSessionTurnMarkClear):        {"Name"},
		string(msgWarnSessionReviewFailed):         {"Name"},
		string(msgWarnSessionProjectPin):           {"Name"},
		string(msgWarnSessionTranscript):           {"Name"},
		string(msgWarnSessionAcceptFailed):         {"Name"},
		string(msgWarnSessionTeardownOverrun):      {"Grace", "Name"},
		string(msgWarnHubTeardownOverrun):          {"Grace"},
		string(msgWarnCommandHandlerOverrun):       {"Grace"},
		string(msgWarnPersistOverrun):              {"Grace"},
		string(msgWarnSeedBridgeUnjoined):          {"Grace"},
		string(msgWarnWarningsDropped):             {"Count"},
		string(msgWarnWriteStillRunning):           nil,
		string(msgWarnSessionSeedTranscript):       {"Name"},
		string(msgWarnSessionUsage):                {"Name"},
		string(msgWarnSessionCompactionNotice):     {"Name"},
		string(msgWarnOwnerLinkFailed):             {"Name"},
		string(msgWarnPluginWritesUnknown):         {"Name", "Value"},
		string(msgWarnConfigIgnored):               {"Fallback", "Name", "Value"},
		string(msgWarnEnvIgnored):                  {"Fallback", "Name", "Value"},
		string(msgWarnContextDeltaFileIgnored):     {"Name", "Path", "Value"},
		string(msgWarnStablePrefixFileIgnored):     {"Name", "Path", "Value"},
		string(msgConfigFallbackUnset):             nil,
		string(msgConfigFallbackOff):               nil,
		string(msgConfigFallbackAsk):               nil,
		string(msgWarnSSHMultiplexingDisabled):     {"Name"},
		string(msgWarnHealthServer):                nil,
		string(msgWarnApprovalsUnreadable):         {"Path"},
		string(msgWarnApprovalsFile):               {"Path"},
		string(msgWarnApprovalsStateRule):          {"Rule"},
		string(msgWarnApprovalsLockedRule):         {"Rule"},
		string(msgWarnContextLimitEnv):             {"Name"},
		string(msgWarnContextLimitUnknownVendor):   {"Name"},
		string(msgWarnHistoryPortMissing):          {"Name"},
		string(msgWarnCompactorPortMissing):        {"Name"},
		string(msgHookNoSession):                   {"Variable"},
		string(msgHookNoToken):                     {"Variable"},
		string(msgApproveAskUnauthenticated):       {"Name"},
		string(msgMcpHeaderUnauthenticated):        {"Name"},
		string(msgMcpHeaderNotYours):               {"Name"},
		string(msgMcpHeaderUnavailable):            {"Name"},
		string(msgMcpHeaderInsecure):               {"Name"},
		string(msgMcpRelayStatus):                  nil,
		string(msgMcpRelayUnauthorized):            nil,
		string(msgMcpRelayStalled):                 nil,
		string(msgMcpRelayTooLarge):                nil,
		string(msgMcpRelayUnreachable):             nil,
		string(msgMcpRelayUnparsable):              nil,
		string(msgMcpRelayInsecureRedirect):        nil,
		string(msgMcpRelayTooManyRedirects):        nil,
		string(msgHookPayloadUnreadable):           nil,
		string(msgHookPayloadTooLarge):             nil,
		string(msgHookNamesNoTool):                 nil,
		string(msgHookNoDaemon):                    {"Socket"},
		string(msgHookCancelled):                   nil,
		string(msgHookDaemonFailed):                nil,
		string(msgHookAnswerUnreadable):            nil,
		string(msgHookOtherEvent):                  {"Event", "Expected"},
		string(msgHookApprovalSocketFailed):        nil,
		string(msgHookApprovalAnswerMismatch):      nil,
		string(msgHookApprovalAnswerInvalid):       nil,
		string(msgHookApprovalForeignPeer):         nil,
		string(msgHookApprovalRequestTooLarge):     nil,
		string(msgHookApprovalAnswerUnreadable):    nil,
		string(msgHookApprovalProtocolMismatch):    nil,
		string(msgHookApprovalTimeout):             {"Wait"},
		string(msgApproveWaitTruncated):            {"Wait", "Bound"},
		string(msgApprovalRequestUnreadable):       nil,
		string(msgApprovalNoDesk):                  nil,
		string(msgApprovalUnknownConsumer):         nil,
		string(msgApprovalRefusalInvalid):          nil,
		string(msgApprovalRefusalTooLarge):         nil,
		string(msgApprovalRefusalTooMany):          nil,
		string(msgApprovalRefusalNoAsker):          nil,
		string(msgApprovalRefusalCancelled):        nil,
		string(msgApprovalRefusalDeadline):         nil,
		string(msgApprovalRefusalStreamClosed):     nil,
		string(msgApprovalRefusalSendFailed):       nil,
		string(msgApprovalRefusalUnclassified):     nil,
		string(msgApprovalRefusalUnknown):          nil,
		string(msgApprovalDenialWithoutReason):     nil,
		string(msgApprovalTimeout):                 {"Request", "Wait"},
		string(msgApprovalEnded):                   {"Request"},
		string(msgApprovalDenied):                  {"Request"},
		string(msgApprovalPlanMode):                {"Request"},
		string(msgApprovalPolicyDenied):            {"Request"},
		string(msgApprovalFleetFull):               {"Request", "Limit"},
		string(msgApprovalSessionFull):             {"Request", "Session", "Limit"},
		string(msgApprovalPickNotOwned):            {"Name"},
		string(msgApprovalPickMalformed):           {"Name"},
		string(msgApprovalRequestNotWaiting):       {"Request"},
		string(msgApprovalOperatorRefused):         nil,
		string(msgApprovalSessionNotRunning):       {"Request", "Session"},
		string(msgApprovalNoExactSubject):          {"Request"},
		string(msgApprovalNoRuleStore):             {"Request"},
		string(msgApprovalRuleNotSaved):            {"Request", "Rule"},
		string(msgApprovalSmartNoModel):            {"Request"},
		string(msgApprovalSmartRateFailed):         {"Request"},
		string(msgApprovalSecretNotRuled):          {"Request"},
		string(msgApprovalLedgerFailed):            {"Error"},
		string(msgHookDecisionUnwritable):          {"Decision"},
		string(msgTelemetryEndpointInvalid):        nil,
		string(msgTelemetryProtocolUnsupported):    nil,
		string(msgTelemetryExporterFailed):         nil,
		string(msgTelemetryDisabledByConfig):       nil,
		string(msgDaemonRestartResumed):            nil,
		string(msgResumePostponed):                 {"Name"},
		string(msgServeInstanceIDMismatchUnused):   {"Have", "Remedy", "Source", "Want"},
		string(msgServeInstanceIDRemedyFlag):       {"Have"},
		string(msgServeInstanceIDRemedyEnv):        {"Have"},
		string(msgServeIDSourceInstanceFlag):       nil,
		string(msgServeIDSourceInstanceEnv):        nil,
		string(msgServeIDSourceInstanceConfig):     nil,
		string(msgServeIDSourceInstanceUnknown):    nil,
		string(msgServeIDSourceOwnerEnv):           nil,
		string(msgServeIDSourceOwnerConfig):        nil,
		string(msgServeIDSourceOwnerUnknown):       nil,
		string(msgCondenseUsage):                   nil,
		string(msgCondenseNoSession):               {"Variable"},
		string(msgCondenseFailed):                  nil,
		string(msgCondenseMarker):                  {"Path"},
		string(msgCondenseSkipped):                 {"Limit"},
		string(msgDiscoverTailnetPort):             {"Value"},
		string(msgPersonExists):                    {"Name"},
		string(msgPersonUnknown):                   {"Name"},
		string(msgPersonIdentityLinked):            {"Name"},
		string(msgConnectionUnknown):               {"Name"},
		string(msgConnectionInUse):                 {"Name", "Session"},
		string(msgConnectionTypeUnknown):           {"Name"},
		string(msgConnectionNameInvalid):           {"Name"},
		string(msgConnectionExists):                {"Name"},
		string(msgConnectionTokenStore):            {"Name"},
		string(msgConnectionTokenForget):           {"Name", "Entry"},
		string(msgAccountTokenRead):                nil,
		string(msgAccountTokenExhausted):           {"Name"},
		string(msgAccountTokenRefused):             {"Name", "Command"},
		string(msgAccountGatewayPrepare):           nil,
		string(msgAccountGatewayApply):             nil,
		string(msgAccountProxyHomeCreate):          nil,
		string(msgConnectionUnknownOwner):          {"Name"},
		string(msgConnectionConnectorsUnreadable):  {"Family"},
		string(msgConnectionLimitInvalid):          {"Name"},
		string(msgConnectionLimitTooLarge):         {"Name", "Max"},
		string(msgConnectionNotKey):                {"Name"},
		string(msgConnectionNoToken):               {"Name"},
		string(msgConnectionVendor):                {"Name", "Vendor"},
		string(msgServeConnectionLog):              nil,
		string(msgHostNameRequired):                {"Verb", "Known"},
		string(msgHostNameRequiredPlain):           {"Known"},
		string(msgHostNotFound):                    {"Name", "Known"},
		string(msgHostNotFoundNone):                {"Name"},
		string(msgHostCarries):                     {"Name", "Commands"},
		string(msgOrgExists):                       {"Name"},
		string(msgOrgUnknown):                      {"Name"},
		string(msgSkillLibUnknown):                 {"Name"},
		string(msgSkillLibExists):                  {"Name"},
		string(msgSkillLibDenied):                  {"Name"},
		string(msgSkillLibReadOnly):                {"Name"},
		string(msgSkillLibUnchanged):               {"Name"},
		string(msgSkillLibMoved):                   {"Name", "Current", "Expected"},
		string(msgSkillLibVersionUnknown):          {"Name", "Version"},
		string(msgSkillLibRefused):                 {"Name"},
		string(msgSkillLibContentChoice):           nil,
		string(msgSkillLibFromLocal):               nil,
		string(msgSkillLibFromRead):                {"Name"},
		string(msgSkillLibNameMissing):             nil,
		string(msgSkillLibNameInvalid):             nil,
		string(msgSkillLibOwnerInvalid):            nil,
		string(msgSkillLibOwnerUnknown):            {"Name"},
		string(msgSkillLibNumber):                  {"Name"},
		string(msgSkillLibToMissing):               nil,
		string(msgSkillLibNoPerson):                nil,
		string(msgSkillLibLimit):                   nil,
		string(msgOrgNotMember):                    {"Name", "Person"},
		string(msgOrgRole):                         {"Name", "Role"},
		string(msgOrgLastAdmin):                    {"Name"},
		string(msgOrgConnectionInOrg):              {"ID", "Name"},
		string(msgOrgInviteUnknown):                nil,
		string(msgOrgInviteExpired):                nil,
		string(msgOrgNameInvalid):                  nil,
		string(msgOrgNameMissing):                  nil,
		string(msgOrgNoPerson):                     nil,
		string(msgOrgTargetInvalid):                nil,
		string(msgOrgTokenMissing):                 nil,
		string(msgOrgMemberMissing):                nil,
		string(msgOrgOwnsConnections):              {"Name"},
		string(msgOrgOwnsSkills):                   {"Name"},
		string(msgOrgSkillUnreadable):              {"Name", "Skills"},
		string(msgAccessRefusalOtherPerson):        nil,
		string(msgAccessRefusalNeedsRole):          nil,
		string(msgAccessRefusalIdentityUnlinked):   nil,
		string(msgAccessRefusalGeneric):            nil,
		string(msgAccessRefusalNameTaken):          nil,
		string(msgSessionChoiceRefused):            {"Name"},
		string(msgMentionAmbiguous):                {"Name", "Sessions"},
		string(msgMentionEmpty):                    {"Name"},
		string(msgMentionRouted):                   {"Name"},
	}
	i18ntest.CheckDeclared(t, declared, hostLocaleSource(t))
	for key, names := range declared {
		if slices.Contains(names, detailParam) {
			t.Errorf("%s declares the cause parameter %s, which splitCauses takes out of the template params", key, detailParam)
		}
	}
}

func TestHostCatalogNeverInterpolatesTheCause(t *testing.T) {
	for _, file := range []string{"en.json", "fr.json"} {
		for _, entry := range readCatalogEntries(t, file) {
			for field, text := range templateFields(entry) {
				if strings.Contains(text, "."+detailParam) {
					t.Errorf("%s: %v %s interpolates %s, which splitCauses takes out of the template params and appends after the text", file, entry["id"], field, detailParam)
				}
			}
		}
	}
}

func readCatalogEntries(t *testing.T, file string) []map[string]any {
	t.Helper()
	raw, err := fs.ReadFile(hostLocaleSource(t), file)
	if err != nil {
		t.Fatal(err)
	}
	var entries []map[string]any
	if err := json.Unmarshal(raw, &entries); err != nil {
		t.Fatal(err)
	}
	return entries
}

func templateFields(entry map[string]any) map[string]string {
	fields := make(map[string]string)
	for field, value := range entry {
		if text, isText := value.(string); isText && field != "id" && field != "description" {
			fields[field] = text
		}
	}
	return fields
}

func renderedHostText(lang i18n.Language, key messageKey, params map[string]any) string {
	return newHostMessages().text(lang, key, params)
}

func TestHostTextRendersEachLanguage(t *testing.T) {
	tests := []struct {
		name   string
		lang   i18n.Language
		key    messageKey
		params map[string]any
		want   string
	}{
		{
			name: "route refusal in french",
			lang: i18n.French,
			key:  msgCoordinationRouteRefused,
			want: "routage refusé",
		},
		{
			name: "route refusal in english",
			lang: i18n.English,
			key:  msgCoordinationRouteRefused,
			want: "route refused",
		},
		{
			name:   "no effect in french",
			lang:   i18n.French,
			key:    msgCompactionNoEffect,
			params: map[string]any{"Percent": 92},
			want:   "compaction automatique sans effet : le contexte reste au-dessus de 92 %, pas de nouvelle tentative avant qu'il repasse sous le seuil",
		},
		{
			name:   "no effect in english",
			lang:   i18n.English,
			key:    msgCompactionNoEffect,
			params: map[string]any{"Percent": 92},
			want:   "automatic compaction had no effect: the context stays above 92 %, no new attempt until it drops below the threshold",
		},
		{
			name:   "unset language falls back to english",
			lang:   i18n.Language(0),
			key:    msgCompactionAt,
			params: map[string]any{"Detail": "disk full"},
			want:   "compactAt: disk full",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := renderedHostText(tt.lang, tt.key, tt.params); got != tt.want {
				t.Fatalf("text(%v, %q) = %q, want %q", tt.lang, tt.key, got, tt.want)
			}
		})
	}
}

func TestCLIHostFaultRendersEachLanguage(t *testing.T) {
	tests := []struct {
		name string
		lang i18n.Language
		want string
	}{
		{"still stopping in french", i18n.French, "l'ancien pont de cette session est encore en arrêt"},
		{"still stopping in english", i18n.English, "the previous bridge of this session is still stopping"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := clitext.Text(tt.lang, clitext.HostFaultStillStopping, nil)
			if err != nil {
				t.Fatalf("clitext.Text: %v", err)
			}
			if got != tt.want {
				t.Fatalf("text = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestKnownCompactFailureNamesEachCause(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		reason string
	}{
		{name: "bridge closed", err: fmt.Errorf("stage: %w", errBridgeGone), reason: eventwire.CompactReasonBridgeGone},
		{name: "no compactor factory", err: errNoCompactorFactory, reason: eventwire.CompactReasonNoCompactorFactory},
		{name: "factory returned no stage", err: errNilCompactor, reason: eventwire.CompactReasonNilCompactor},
		{name: "no compactor plugin", err: errNoCompactorPlugin, reason: eventwire.CompactReasonNoCompactorPlugin},
		{name: "history port not implemented", err: fmt.Errorf("stage: %w", historywire.ErrNoHistoryEditor), reason: eventwire.CompactReasonNoHistoryPort},
		{name: "history call timed out", err: fmt.Errorf("%w: %w", errHistoryTimeout, context.DeadlineExceeded), reason: eventwire.CompactReasonHistoryTimeout},
		{name: "history too large", err: fmt.Errorf("stage: %w", historywire.ErrHistoryTooLarge), reason: eventwire.CompactReasonHistoryTooLarge},
		{name: "too many edits", err: fmt.Errorf("stage: %w", errTooManyEdits), reason: eventwire.CompactReasonTooManyEdits},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reason, known := knownCompactFailure(tt.err)
			if !known || reason != tt.reason {
				t.Fatalf("knownCompactFailure = %q, %t, want %q", reason, known, tt.reason)
			}
		})
	}
	if _, known := knownCompactFailure(errors.New("unclassified")); known {
		t.Fatal("an unclassified failure must not name a cause")
	}
}

func TestHostMessagesBuildTheCatalogOnce(t *testing.T) {
	messages := newHostMessages()
	first, err := messages.catalog()
	if err != nil {
		t.Fatal(err)
	}
	second, err := messages.catalog()
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatal("the host catalog is built again on each call, want it memoized")
	}
}

func TestHostTextFallsBackToEnglishWhenFrenchDoesNotRender(t *testing.T) {
	source := fstest.MapFS{
		"en.json": {Data: []byte(`[{"id":"probe","description":"probe","other":"english"},{"id":"broken","description":"broken","other":"english {{.Detail.Nope}}"}]`)},
		"fr.json": {Data: []byte(`[{"id":"probe","description":"sonde","other":"français {{.Detail.Nope}}"},{"id":"broken","description":"cassé","other":"français {{.Detail.Nope}}"}]`)},
	}
	messages := &hostMessages{catalog: func() (*i18n.Catalog, error) {
		return i18n.NewCatalog(slog.Default(), source)
	}, cliMessages: clitext.NewMessages()}
	params := map[string]any{detailParam: "disk full"}
	if got := messages.text(i18n.French, "probe", params); got != "english: disk full" {
		t.Fatalf("text in french = %q, want the english text", got)
	}
	if got := messages.text(i18n.French, "broken", params); got == "broken" || got == "" {
		t.Fatalf("text of a key that renders in no language = %q, want the render error", got)
	}
}

func countingOwner() (*hostMessages, *int) {
	built := sync.OnceValues(buildHostCatalog)
	catalogueLookups := 0
	owner := &hostMessages{catalog: func() (*i18n.Catalog, error) {
		catalogueLookups++
		return built()
	}, cliMessages: clitext.NewMessages()}
	return owner, &catalogueLookups
}

func wrapChain(owner *hostMessages, depth int) error {
	err := errors.New("disque plein")
	return wrapLevels(owner, err, depth)
}

func wrapLevels(owner *hostMessages, err error, depth int) error {
	for range depth {
		err = wrapHost(owner, err, msgServeLoadState, nil)
	}
	return err
}

func TestOneOwnerKeepsOneCatalogueAcrossEveryRenderPath(t *testing.T) {
	owner, catalogueLookups := countingOwner()
	expectLookups := func(path string, want int, render func()) {
		t.Helper()
		before := *catalogueLookups
		render()
		if got := *catalogueLookups - before; got != want {
			t.Fatalf("%s looked up the owner's catalogue %d times, want exactly %d: a render that goes through another owner changes this count", path, got, want)
		}
	}

	driver := newSessionDriver(owner, clitext.NewMessages(), "alpha", nil, nil, nil, io.Discard)
	driver.operator = fixedLanguage(i18n.French)
	expectLookups("the session driver", 1, func() {
		driver.hostText(msgWarnSessionStart, map[string]any{nameParam: "alpha"})
	})
	expectLookups("warnTo", 1, func() {
		warnTo(owner, io.Discard, i18n.French, msgWarnSessionStart, map[string]any{nameParam: "alpha", detailParam: errors.New("boom")})
	})
	top := wrapHost(owner, wrapChain(owner, 1), msgWarnSessionStart, map[string]any{nameParam: "digest"})
	var englishTop, frenchTop error
	expectLookups("localizeHostError in English over two levels", 2, func() {
		englishTop = localizeHostError(owner, clitext.NewMessages(), i18n.English, top)
	})
	expectLookups("localizeHostError in French over two levels", 8, func() {
		frenchTop = localizeHostError(owner, clitext.NewMessages(), i18n.French, top)
	})
	const wantEnglish = `herrscher serve: session "digest": load state: disque plein`
	const wantFrench = `herrscher serve : session "digest" : chargement de l'état impossible : disque plein`
	if got := englishTop.Error(); got != wantEnglish {
		t.Fatalf("localizeHostError in English rendered %q, want %q", got, wantEnglish)
	}
	if got := frenchTop.Error(); got != wantFrench {
		t.Fatalf("localizeHostError in French rendered %q, want %q", got, wantFrench)
	}
	expectLookups("Error() over two levels", 2, func() {
		_ = top.Error()
	})
	expectLookups("errorTextIn in French over two levels", 8, func() {
		errorTextIn(owner, i18n.French, top)
	})
}

func TestCatalogueLookupsGrowAsDepthSquaredInFrench(t *testing.T) {
	for depth := 1; depth <= 4; depth++ {
		t.Run(fmt.Sprintf("depth %d", depth), func(t *testing.T) {
			owner, catalogueLookups := countingOwner()
			chain := wrapChain(owner, depth)
			*catalogueLookups = 0
			_ = chain.Error()
			if got := *catalogueLookups; got != depth {
				t.Fatalf("English over %d levels looked up the catalogue %d times, want %d (one per level)", depth, got, depth)
			}
			*catalogueLookups = 0
			errorTextIn(owner, i18n.French, chain)
			if want := depth*depth + 2*depth; *catalogueLookups != want {
				t.Fatalf("French over %d levels looked up the catalogue %d times, want %d (n² + 2n)", depth, *catalogueLookups, want)
			}
		})
	}
}

func TestErrorsIsSurvivesATypedNilRemoteResolveError(t *testing.T) {
	var nilRemote *RemoteResolveError
	var err error = nilRemote
	if errors.Is(err, errors.New("cible")) {
		t.Fatal("a typed nil RemoteResolveError matched a foreign target")
	}
	if errors.Is(fmt.Errorf("contexte: %w", err), errors.New("cible")) {
		t.Fatal("a typed nil RemoteResolveError inside a wrap matched a foreign target")
	}
}

func typedNilLocalizables() []error {
	return []error{
		(*hostWrapError)(nil),
		(*pluginKindReservedError)(nil),
		(*pluginKindClaimedError)(nil),
		(*RemoteResolveError)(nil),
		(*gatewayEnvUnsupportedError)(nil),
		(*unsafeTarMemberError)(nil),
		(*instanceIDMismatchError)(nil),
		(*remoteAccountError)(nil),
		(*orphanedSessionError)(nil),
		(*seedTimedOutError)(nil),
		(*orphanReportError)(nil),
	}
}

func TestNilLocalizableInsideAJoinKeepsTheTextOfItsBranches(t *testing.T) {
	owner := newHostMessages()
	cause := wrapHost(owner, errors.New("disque plein"), msgServeLoadState, nil)
	var nilWrap *hostWrapError
	err := errors.Join(fmt.Errorf("a: %w", cause), nilWrap)
	if got, want := localizeHostError(owner, clitext.NewMessages(), i18n.English, err).Error(), "a: load state: disque plein\n<nil>"; got != want {
		t.Fatalf("a typed nil under errors.Join rendered %q in English, want %q", got, want)
	}
	if got, want := localizeHostError(owner, clitext.NewMessages(), i18n.French, err).Error(), "a: chargement de l'état impossible : disque plein\n<nil>"; got != want {
		t.Fatalf("a typed nil under errors.Join rendered %q in French, want %q", got, want)
	}
}

func TestErrorsIsSurvivesEveryLocalizableTypedNil(t *testing.T) {
	owner := newHostMessages()
	foreign := errors.New("cible")
	params := map[string]any{nameParam: "digest"}
	plainWrap := wrapHost(owner, errors.New("<nil>"), msgWarnSessionStart, params)
	for _, typedNil := range typedNilLocalizables() {
		wrapped := wrapHost(owner, typedNil, msgWarnSessionStart, params)
		assertTypedNilMatchesNothing(t, typedNil, wrapped, foreign)
		for _, lang := range []i18n.Language{i18n.French, i18n.English} {
			assertTypedNilRendersAsNilText(t, owner, lang, typedNil, wrapped, plainWrap)
		}
	}
}

func assertTypedNilMatchesNothing(t *testing.T, typedNil, wrapped, foreign error) {
	t.Helper()
	if errors.Is(typedNil, foreign) {
		t.Fatalf("a typed nil %T matched a foreign target", typedNil)
	}
	if errors.Is(fmt.Errorf("contexte: %w", typedNil), foreign) {
		t.Fatalf("a typed nil %T inside a %%w wrap matched a foreign target", typedNil)
	}
	if errors.Is(wrapped, foreign) {
		t.Fatalf("a typed nil %T inside a host wrap matched a foreign target", typedNil)
	}
}

func assertTypedNilRendersAsNilText(t *testing.T, owner *hostMessages, lang i18n.Language, typedNil, wrapped, plainWrap error) {
	t.Helper()
	if got, want := localizeHostError(owner, clitext.NewMessages(), lang, typedNil).Error(), "<nil>"; got != want {
		t.Fatalf("a bare typed nil %T rendered %q in %v, want %q", typedNil, got, lang, want)
	}
	if got, want := localizeHostError(owner, clitext.NewMessages(), lang, fmt.Errorf("contexte: %w", typedNil)).Error(), "contexte: <nil>"; got != want {
		t.Fatalf("a typed nil %T under %%w rendered %q in %v, want %q", typedNil, got, lang, want)
	}
	if got, want := localizeHostError(owner, clitext.NewMessages(), lang, errors.Join(errors.New("a"), typedNil)).Error(), "a\n<nil>"; got != want {
		t.Fatalf("a typed nil %T under errors.Join rendered %q in %v, want %q", typedNil, got, lang, want)
	}
	if got, want := localizeHostError(owner, clitext.NewMessages(), lang, wrapped).Error(), localizeHostError(owner, clitext.NewMessages(), lang, plainWrap).Error(); got != want {
		t.Fatalf("a typed nil %T in a host wrap rendered %q in %v, want %q", typedNil, got, lang, want)
	}
}

func TestLocalizeHostErrorTranslatesASentinelBesideATypedNil(t *testing.T) {
	owner := newHostMessages()
	var nilWrap *hostWrapError
	err := errors.Join(fmt.Errorf("a: %w", errHubClosed), nilWrap)
	if got, want := localizeHostError(owner, clitext.NewMessages(), i18n.French, err).Error(), "a: le démon s'arrête et ne démarre plus de session\n<nil>"; got != want {
		t.Fatalf("a sentinel beside a typed nil rendered %q in French, want %q", got, want)
	}
	if got, want := localizeHostError(owner, clitext.NewMessages(), i18n.English, err).Error(), "a: the daemon is shutting down and starts no session\n<nil>"; got != want {
		t.Fatalf("a sentinel beside a typed nil rendered %q in English, want %q", got, want)
	}
}

func TestLocalizeHostErrorTranslatesALocalizableAfterATypedNil(t *testing.T) {
	owner := newHostMessages()
	var nilWrap *hostWrapError
	err := errors.Join(nilWrap, wrapHost(owner, errors.New("disque plein"), msgServeLoadState, nil))
	if got, want := localizeHostError(owner, clitext.NewMessages(), i18n.French, err).Error(), "<nil>\nchargement de l'état impossible : disque plein"; got != want {
		t.Fatalf("a typed nil before a localizable rendered %q in French, want %q", got, want)
	}
	if got, want := localizeHostError(owner, clitext.NewMessages(), i18n.English, err).Error(), "<nil>\nload state: disque plein"; got != want {
		t.Fatalf("a typed nil before a localizable rendered %q in English, want %q", got, want)
	}
}

func TestLocalizeHostErrorTranslatesANestedJoinBehindATypedNil(t *testing.T) {
	owner := newHostMessages()
	var nilWrap *hostWrapError
	inner := errors.Join(nilWrap, wrapHost(owner, errors.New("disque plein"), msgServeLoadState, nil))
	err := errors.Join(errors.New("a"), inner)
	if got, want := localizeHostError(owner, clitext.NewMessages(), i18n.French, err).Error(), "a\n<nil>\nchargement de l'état impossible : disque plein"; got != want {
		t.Fatalf("a localizable in a nested join rendered %q in French, want %q", got, want)
	}
	if got, want := localizeHostError(owner, clitext.NewMessages(), i18n.English, err).Error(), "a\n<nil>\nload state: disque plein"; got != want {
		t.Fatalf("a localizable in a nested join rendered %q in English, want %q", got, want)
	}
}

func TestLocalizeHostErrorFallsBackToEnglishWhenEveryLocalizableIsATypedNil(t *testing.T) {
	owner := newHostMessages()
	var nilWrap *hostWrapError
	var nilRemote *RemoteResolveError
	err := errors.Join(nilWrap, nilRemote)
	for _, lang := range []i18n.Language{i18n.French, i18n.English} {
		if got, want := localizeHostError(owner, clitext.NewMessages(), lang, err).Error(), "<nil>\n<nil>"; got != want {
			t.Fatalf("a join of typed nils rendered %q in %v, want the english text %q", got, lang, want)
		}
	}
}

func TestEveryLocalizableTypedNilRendersAsNilText(t *testing.T) {
	owner := newHostMessages()
	params := map[string]any{nameParam: "digest"}
	for _, typedNil := range typedNilLocalizables() {
		for _, lang := range []i18n.Language{i18n.French, i18n.English} {
			got := errorTextIn(owner, lang, wrapHost(owner, typedNil, msgWarnSessionStart, params))
			want := errorTextIn(owner, lang, wrapHost(owner, errors.New("<nil>"), msgWarnSessionStart, params))
			if got != want {
				t.Fatalf("a typed nil %T rendered %q in %v, want the text of a nil cause %q", typedNil, got, lang, want)
			}
		}
	}
}

func TestLocalizeHostErrorSurvivesATypedNilInTheChain(t *testing.T) {
	owner := newHostMessages()
	params := map[string]any{nameParam: "digest"}
	var nilWrap *hostWrapError
	nested := wrapHost(owner, nilWrap, msgWarnSessionStart, params)
	plain := wrapHost(owner, errors.New("<nil>"), msgWarnSessionStart, params)
	for _, lang := range []i18n.Language{i18n.French, i18n.English} {
		got := fmt.Sprint(localizeHostError(owner, clitext.NewMessages(), lang, nested))
		want := fmt.Sprint(localizeHostError(owner, clitext.NewMessages(), lang, plain))
		if got != want {
			t.Fatalf("a typed nil in the chain rendered %q in %v, want %q", got, lang, want)
		}
		if top := fmt.Sprint(localizeHostError(owner, clitext.NewMessages(), lang, nilWrap)); top != "<nil>" {
			t.Fatalf("a top-level typed nil rendered %q in %v, want <nil>", top, lang)
		}
	}
}

func TestWrapHostErrorRendersThroughItsOwnerCatalog(t *testing.T) {
	owner := &hostMessages{catalog: func() (*i18n.Catalog, error) {
		return nil, errors.New("catalogue indisponible")
	}, cliMessages: clitext.NewMessages()}
	err := wrapHost(owner, errors.New("boom"), msgServeLoadState, nil)
	if got := err.Error(); got != "catalogue indisponible" {
		t.Fatalf("Error() = %q, want the text of its own owner's catalog", got)
	}
}

func TestErrorTextKeepsTheWrapperPrefix(t *testing.T) {
	messages := newHostMessages()
	inner := requireHostWrap(t, wrapHost(messages, errors.New("boom"), msgServeLoadState, nil))
	err := fmt.Errorf("ctx: %w", inner)
	want := "ctx: " + inner.render(messages, i18n.French)
	if got := errorTextIn(messages, i18n.French, err); got != want {
		t.Fatalf("errorTextIn = %q, want %q", got, want)
	}
	repeated := fmt.Errorf("%s: %w", inner.render(messages, i18n.English), inner)
	wantRepeated := inner.render(messages, i18n.English) + ": " + inner.render(messages, i18n.French)
	if got := errorTextIn(messages, i18n.French, repeated); got != wantRepeated {
		t.Fatalf("errorTextIn with the english text repeated = %q, want %q", got, wantRepeated)
	}
}

func TestErrorTextLocalisesOnlyTheFirstOfTwoSiblingErrors(t *testing.T) {
	messages := newHostMessages()
	first := requireHostWrap(t, wrapHost(messages, errors.New("premier"), msgServeLoadState, nil))
	second := requireHostWrap(t, wrapHost(messages, errors.New("second"), msgServeLoadState, nil))
	err := fmt.Errorf("%w: %w", first, second)
	want := first.render(messages, i18n.French) + ": " + second.Error()
	if got := errorTextIn(messages, i18n.French, err); got != want {
		t.Fatalf("errorTextIn of two wrapped errors = %q, want %q", got, want)
	}
}

func TestErrorTextKeepsTheTextOfEveryJoinedBranch(t *testing.T) {
	messages := newHostMessages()
	inner := requireHostWrap(t, wrapHost(messages, errors.New("boom"), msgServeLoadState, nil))
	err := errors.Join(inner, errors.New("close"))
	want := inner.render(messages, i18n.French) + "\n" + "close"
	if got := errorTextIn(messages, i18n.French, err); got != want {
		t.Fatalf("errorTextIn of a join = %q, want %q", got, want)
	}
}

func TestGitRefusalWrappedByCheckpointReadsInFrench(t *testing.T) {
	err := fmt.Errorf("git commit: fatal: %w", gitenv.UnknownVerbError{Verb: "lfs"})
	text := errorTextIn(newHostMessages(), i18n.French, err)
	if !strings.Contains(text, "refusé : lfs n'est pas une commande autorisée") {
		t.Fatalf("the refusal is not in French: %q", text)
	}
	if strings.Contains(text, "refused: lfs is not") {
		t.Fatalf("the English refusal is still shown: %q", text)
	}
}

func requireHostWrap(t *testing.T, err error) *hostWrapError {
	t.Helper()
	wrapped, isHostWrap := errors.AsType[*hostWrapError](err)
	if !isHostWrap {
		t.Fatalf("wrapHost returned %T, want *hostWrapError", err)
	}
	return wrapped
}
