package clitext

// Keys of the faults of a worker models file.
const (
	WorkerModelsDuplicateRole          = "cli.worker_models.duplicate_role"
	WorkerModelsInvalidModel           = "cli.worker_models.invalid_model"
	WorkerModelsInvalidRole            = "cli.worker_models.invalid_role"
	WorkerModelsMissingSeparator       = "cli.worker_models.missing_separator"
	WorkerModelsUnreadableDanglingLink = "cli.worker_models.unreadable_dangling_link"
	WorkerModelsUnreadableDirectory    = "cli.worker_models.unreadable_directory"
	WorkerModelsUnreadableOther        = "cli.worker_models.unreadable_other"
	WorkerModelsUnreadablePermission   = "cli.worker_models.unreadable_permission"
)

func workerModelsKeys() map[Key][]string {
	return map[Key][]string{
		WorkerModelsDuplicateRole:          {ParamLine, ParamName},
		WorkerModelsInvalidModel:           {ParamLine, ParamName},
		WorkerModelsInvalidRole:            {ParamLine, ParamName},
		WorkerModelsMissingSeparator:       {ParamLine, ParamName},
		WorkerModelsUnreadableDanglingLink: {ParamName},
		WorkerModelsUnreadableDirectory:    {ParamName},
		WorkerModelsUnreadableOther:        {ParamName},
		WorkerModelsUnreadablePermission:   {ParamName},
	}
}
