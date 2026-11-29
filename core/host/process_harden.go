package host

// HardenProcess asks the kernel to refuse other processes of the same user access to this process's memory and initial environment, where the platform supports it.
func HardenProcess() error {
	return setNotDumpable()
}
