package host

type revertSeams struct {
	swapSeams

	beforeFingerprint func(file string)
	beforeFolder      func(file string)
	afterStage        func(file string)
	beforeFill        func(file string)
	beforeRename      func(file string)
	beforeRootHash    func(file string)
	beforeRootOpen    func(file string)
}

type swapSeams struct {
	afterSwap      func(file string)
	beforeSettle   func(file string)
	beforeExchange func(file string)
	beforeRestore  func(file string)
}
