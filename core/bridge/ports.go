package bridge

import (
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher/core/internal/lease"
)

func compactorOf(engine backend.Backend) (backend.Compactor, bool) {
	compactor, ok := lease.Unwrap(engine).(backend.Compactor)
	return compactor, ok
}

func resumeAwareOf(engine backend.Backend) (backend.ResumeAware, bool) {
	resumer, ok := lease.Unwrap(engine).(backend.ResumeAware)
	return resumer, ok
}

func fileProducerOf(engine backend.Backend) (backend.FileProducer, bool) {
	producer, ok := lease.Unwrap(engine).(backend.FileProducer)
	return producer, ok
}

func choiceInjectorOf(engine backend.Backend) (backend.ChoiceInjector, bool) {
	injector, ok := lease.Unwrap(engine).(backend.ChoiceInjector)
	return injector, ok
}

func skillNativeOf(engine backend.Backend) (backend.SkillNative, bool) {
	native, ok := lease.Unwrap(engine).(backend.SkillNative)
	return native, ok
}

func historyEditorOf(engine backend.Backend) (backend.HistoryEditor, bool) {
	editor, ok := lease.Unwrap(engine).(backend.HistoryEditor)
	return editor, ok
}
