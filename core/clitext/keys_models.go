package clitext

// Keys of the failures of the model cache.
const (
	ModelsCacheDecode  = "cli.models.cache_decode"
	ModelsCacheDir     = "cli.models.cache_dir"
	ModelsCacheDirOpen = "cli.models.cache_dir_open"
	ModelsCacheEncode  = "cli.models.cache_encode"
	ModelsCacheRead    = "cli.models.cache_read"
	ModelsCacheReplace = "cli.models.cache_replace"
)

func modelsKeys() map[Key][]string {
	return map[Key][]string{
		ModelsCacheDecode:  nil,
		ModelsCacheDir:     nil,
		ModelsCacheDirOpen: nil,
		ModelsCacheEncode:  nil,
		ModelsCacheRead:    nil,
		ModelsCacheReplace: nil,
	}
}
