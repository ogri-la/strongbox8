package strongbox

// the largest download of each kind strongbox accepts, in bytes.
// a larger download fails, see `http_utils.ErrTooLarge`. values and their reasons are in
// `docs/security-review.md`, "Size data".
const (
	MAX_ZIP_BYTES       int64 = 50 << 20 // 99% of addon downloads in GitHub catalogue data
	MAX_CATALOGUE_BYTES int64 = 32 << 20 // the full catalogue is 4.4 MB
	MAX_API_BYTES       int64 = 16 << 20 // a host's JSON response
	MAX_SMALL_FILE      int64 = 1 << 20  // a `release.json` or `.toc` file fetched from a host
)

// limits on the contents of an addon zip, read from its central directory before
// anything is extracted.
const (
	MAX_ZIP_UNPACKED_BYTES int64 = 1 << 30 // declared total of every entry
	MAX_ZIP_ENTRIES              = 50_000
	MAX_ZIP_PATH_DEPTH           = 32  // path segments in one entry name
	MAX_ZIP_SEGMENT_BYTES        = 255 // bytes in one path segment
)
